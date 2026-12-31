package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/directory"
)

// How much a person's files, and a shared drive's, may take of the storage, by
// the administrators' limits, and whether what comes fits. What is written
// asks as its bytes are in (roomFor); what only becomes another's — moved
// into a shared drive or out of one, or given to a new owner — asks
// before anything of it goes (shortBy), and is refused where it is past
// the limit: else whoever it came to could save nothing from then on, for what
// someone else did. What leaves counts for no one's limit, however far past it
// they are.

// limitFor is the storage limit that holds for a shared drive's files, by
// its unit's setting, or a person's, by theirs, and what is used of it;
// limited is false where there is none.
func (api *API) limitFor(ctx context.Context, q querier, driveID, ownerID string) (limit, used int64, limited bool, err error) {
	var values directory.Values
	if driveID != "" {
		// An app's place counts against no one's storage: the disk's room bounds it.
		if app, err := api.appOf(ctx, q, driveID); err != nil || app != "" {
			return 0, 0, false, err
		}
		unit := ""
		if unit, err = driveUnit(ctx, q, driveID); err == nil {
			values, err = api.directory.Setting(ctx, unit, driveStorageLimit)
		}
	} else {
		values, err = api.directory.SettingFor(ctx, ownerID, userStorageLimit)
	}
	if err != nil || !values.Flag("limitEnabled") {
		return 0, 0, false, err
	}
	used, err = usedBy(ctx, q, driveID, ownerID)
	return int64(values.Number("limitBytes")), used, true, err
}

// usedBy is what a shared drive's files take, or a person's in My Drive,
// as the drive keeps it (the usage table).
func usedBy(ctx context.Context, q querier, driveID, ownerID string) (int64, error) {
	owner := ownerID
	if driveID != "" {
		owner = ""
	}
	var used int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT bytes FROM usage WHERE owner_id = ? AND drive_id = ?), 0)`, owner, driveID).Scan(&used)
	return used, err
}

// roomFor refuses a write of the person's that added bytes past the storage
// limit of the shared drive or the owner the item counts against (noRoom).
func (api *API) roomFor(ctx context.Context, q querier, person member, fileID string, added int64) error {
	if added <= 0 {
		return nil
	}
	var drive, owner sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT drive_id, owner_id FROM files WHERE id = ?`, fileID).Scan(&drive, &owner); err != nil {
		return err
	}
	if !drive.Valid && !owner.Valid {
		return nil
	}
	limit, used, limited, err := api.limitFor(ctx, q, drive.String, owner.String)
	if err != nil || !limited || used <= limit {
		return err
	}
	return api.noRoom(ctx, q, person, drive.String, owner.String)
}

// shortBy is how many bytes a shared drive's storage limit, or a person's, is
// short of for added more, 0 where they fit.
func (api *API) shortBy(ctx context.Context, q querier, driveID, ownerID string, added int64) (int64, error) {
	if added <= 0 || driveID == "" && ownerID == "" {
		return 0, nil
	}
	limit, used, limited, err := api.limitFor(ctx, q, driveID, ownerID)
	if err != nil || !limited {
		return 0, err
	}
	return max(used+added-limit, 0), nil
}

// storageFull is the reason of every refusal for storage that is full,
// whosever it is, as the Drive API gives it.
const storageFull = "storageQuotaExceeded"

// noRoom is the refusal of a write of the person's for the storage it counts
// against being full: a shared drive's, or its owner's. Whose it is, where it
// isn't the person's own, is said beside the reason (leafenStorage), as
// nothing the person deletes makes room in it: the owner by the name and
// address the file itself gives of them to whoever may write to it.
func (api *API) noRoom(ctx context.Context, q querier, person member, driveID, ownerID string) error {
	refusal := &apiError{status: http.StatusForbidden, reason: storageFull}
	switch {
	case driveID != "":
		refusal.message = "The shared drive's storage limit has been reached."
		refusal.storage = &fullStorageWire{Of: "drive"}
	case ownerID == person.UserID:
		refusal.message = "The user's Drive storage quota has been exceeded."
	default:
		refusal.message = "The Drive storage quota of the file's owner has been exceeded."
		refusal.storage = &fullStorageWire{Of: "owner"}
		err := q.QueryRowContext(ctx, `SELECT display_name, email_address FROM members WHERE user_id = ?`, ownerID).
			Scan(&refusal.storage.DisplayName, &refusal.storage.EmailAddress)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return refusal
}

// serverFull is the refusal of content the server's disk has no room for,
// whoever's storage it would count against.
func serverFull() *apiError {
	return &apiError{status: http.StatusForbidden, reason: storageFull,
		message: "The server's disk is almost full. Ask the server's administrator to free space; this works again once there is room.",
		storage: &fullStorageWire{Of: "server"}}
}

// goesInto refuses the person's taking an item and all it holds into another
// drive, a shared one or a person's own, past its storage limit, saying how
// many bytes it is short of.
func (api *API) goesInto(ctx context.Context, q querier, person member, item, driveID, ownerID string) error {
	var added int64
	if err := q.QueryRowContext(ctx, `WITH RECURSIVE inside(id) AS (SELECT ? UNION SELECT f.id FROM files f JOIN inside ON f.parent_id = inside.id)
		SELECT COALESCE(SUM(COALESCE(f.size, 0) + f.kept_bytes), 0) FROM inside JOIN files f ON f.id = inside.id`, item).Scan(&added); err != nil {
		return err
	}
	short, err := api.shortBy(ctx, q, driveID, ownerID, added)
	if err != nil || short == 0 {
		return err
	}
	return about(api.noRoom(ctx, q, person, driveID, ownerID), strconv.FormatInt(short, 10))
}

// mayOwn refuses giving files to someone who can't have them, before any goes:
// from outside the organization, with the drive turned off, or with no room
// for their bytes; short says how many they are short of.
func (api *API) mayOwn(ctx context.Context, q querier, userID string, added int64) (short int64, err error) {
	if outside, err := api.isOutside(ctx, userID); err != nil || outside {
		if err == nil {
			err = forbidden("invalidSharingRequest", "Ownership can't go to someone outside the organization.")
		}
		return 0, err
	}
	var refused *apiError
	if err := api.serviceAllows(ctx, userID, false); errors.As(err, &refused) {
		return 0, errReceiverOff
	} else if err != nil {
		return 0, err
	}
	return api.shortBy(ctx, q, "", userID, added)
}

// receiverFull refuses giving files to someone with no room for them: about is
// whose it is, or how many bytes they are short of.
func receiverFull(whom string) error {
	return about(forbidden(storageFull, "The Drive storage quota of the person the files go to has been exceeded."), whom)
}

// errReceiverOff refuses giving files to someone who couldn't open them.
var errReceiverOff = forbidden("receiverDriveOff", "The person the files go to can't use Leafen Drive: their account or the drive is turned off for them.")
