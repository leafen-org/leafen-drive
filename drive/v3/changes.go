package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// startPageToken answers changes.getStartPageToken: where a client starts
// reading the change log from now on. It and changes.list answer with the
// records of contracts/drive-changes-wire.json.
func (api *API) startPageToken(response http.ResponseWriter, request *http.Request, person member) {
	if drive := request.URL.Query().Get("driveId"); drive != "" {
		if role, err := api.memberRole(request.Context(), api.store.DB(), person, drive); err != nil || role == "" {
			writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+drive)
			return
		}
	}
	next, err := api.nextChange(request.Context())
	if err != nil {
		writeBackendError(response, err)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, startPageTokenWire{Kind: "drive#startPageToken", StartPageToken: strconv.FormatInt(next, 10)})
}

// listChanges answers changes.list: the changes from the page token on to
// the items the person may see and is told of (told_of.go), each with its item
// as it is now, and one of these they may no longer see as removed. As in the
// Drive API, it leaves out shared drives unless they are asked for
// (includeItemsFromAllDrives, or driveId for one of them), and the removed
// ones (includeRemoved) and all outside the person's My Drive
// (restrictToMyDrive) where asked.
//
// Each change is told with its item as it is now, so a page tells an item
// once, at the last of its changes there: told again for each, a client would
// take the same item as often as it changed.
func (api *API) listChanges(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	from, ok := changeAtOf(values.Get("pageToken"))
	if !ok {
		writeError(response, http.StatusBadRequest, "required", "Required parameter: pageToken")
		return
	}
	size := 100
	if text := values.Get("pageSize"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeInvalid(response, "Invalid value for pageSize.")
			return
		}
		size = parsed
	}
	ctx := request.Context()
	db := api.store.DB()
	wanted, err := api.changesWanted(ctx, person, values)
	if err != nil {
		writeFailure(response, err)
		return
	}
	held := api.rolesOf(db, person)
	entries, next, err := api.changesFrom(ctx, held, from, size)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := changeListWire{Kind: "drive#changeList"}
	changes, told := []*changeWire{}, map[string]int{}
	seen := map[string]bool{}
	tell := func(id string, change *changeWire) {
		if before, again := told[id]; again {
			changes[before] = nil
		}
		told[id] = len(changes)
		changes = append(changes, change)
	}
	for _, row := range entries {
		if row.item == "" {
			continue
		}
		if row.kind == "drive" {
			if !wanted.Shared || wanted.Mine || wanted.Drive != "" && wanted.Drive != row.item {
				continue
			}
			// A shared drive's own change, to its members.
			drive, err := api.loadDrive(ctx, db, person, row.item)
			switch {
			case err == nil && drive.role != "":
				tell(drive.id, &changeWire{Kind: "drive#change", ChangeType: "drive", DriveID: drive.id, Time: row.when, Drive: drive.resource()})
			case errors.Is(err, sql.ErrNoRows):
				// Deleted, to those who were its members.
				if was, _ := api.wasMember(ctx, db, person, row.item); was {
					tell(row.item, &changeWire{Kind: "drive#change", ChangeType: "drive", DriveID: row.item, Time: row.when, Removed: true})
				}
			case err != nil:
				writeBackendError(response, err)
				return
			}
			continue
		}
		item, role, hears, err := api.heard(ctx, held, wanted, row, seen[row.item])
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if !hears {
			continue
		}
		change := &changeWire{Kind: "drive#change", ChangeType: row.kind, FileID: row.item, Time: row.when, Removed: item == nil}
		if item != nil {
			if change.File, err = api.resourceOf(ctx, person, item, role, held); err != nil {
				writeBackendError(response, err)
				return
			}
		}
		seen[row.item] = true
		tell(row.item, change)
	}
	answer.Changes = slices.DeleteFunc(changes, func(change *changeWire) bool { return change == nil })
	var files []*fileWire
	for _, change := range answer.Changes {
		if change.File != nil {
			files = append(files, change.File)
		}
	}
	if err := api.addLabels(ctx, person, values.Get("includeLabels"), files); err != nil {
		writeBackendError(response, err)
		return
	}
	if next.more {
		answer.NextPageToken = next.at.token()
	} else {
		answer.NewStartPageToken = next.at.token()
	}
	fields := values.Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,newStartPageToken,changes(kind,changeType,fileId,removed,time,file(" + defaultFileFields + "))"
	}
	writeFields(response, fields, answer)
}

// changesWanted is which changes a client asks for.
type changesWanted struct {
	Drive   string `json:"drive,omitempty"`
	Shared  bool   `json:"shared,omitempty"`
	Removed bool   `json:"removed,omitempty"`
	Mine    bool   `json:"mine,omitempty"`
}

// changesWanted reads them from a request's parameters.
func (api *API) changesWanted(ctx context.Context, person member, values url.Values) (changesWanted, error) {
	wanted := changesWanted{Drive: values.Get("driveId"), Shared: values.Get("includeItemsFromAllDrives") == "true",
		Removed: values.Get("includeRemoved") != "false", Mine: values.Get("restrictToMyDrive") == "true"}
	if wanted.Drive == "" {
		return wanted, nil
	}
	if !wanted.Shared {
		return wanted, invalid("The driveId parameter needs includeItemsFromAllDrives.")
	}
	role, err := api.memberRole(ctx, api.store.DB(), person, wanted.Drive)
	if err == nil && role == "" {
		err = &apiError{status: http.StatusNotFound, reason: "notFound", message: "Shared drive not found: " + wanted.Drive}
	}
	return wanted, err
}

// hearsOf says whether a change to an item, or a shared drive, is among them
// and the person's to hear of, as the list gives it; left is the folder a
// move took the item out of, taken whom a permission taken off it reached.
// One of a member's is of a group, id, and whom it took in or let go, taken.
// Whoever a change takes the item, or the drive, from hears of it too.
func (api *API) hearsOf(ctx context.Context, known *roles, wanted changesWanted, kind, id, left, taken string) (bool, error) {
	db, person := api.store.DB(), known.person
	if kind == changeOfMember {
		if taken != "user:"+person.UserID {
			return false, nil
		}
		return api.hearsOfGroup(ctx, person, wanted, id)
	}
	if kind == "drive" {
		if !wanted.Shared || wanted.Mine || wanted.Drive != "" && wanted.Drive != id {
			return false, nil
		}
		role, err := api.memberRole(ctx, db, person, id)
		if err != nil || role != "" {
			return role != "", err
		}
		return api.wasMember(ctx, db, person, id)
	}
	_, _, hears, err := api.heard(ctx, known, wanted, changeRow{item: id, left: left, taken: taken}, false)
	if err == nil && !hears && !wanted.Mine {
		var inside []string
		inside, err = known.toldInside(ctx, id, left, taken)
		for at := 0; err == nil && !hears && at < len(inside); at++ {
			_, _, hears, err = api.heard(ctx, known, wanted, changeRow{item: inside[at]}, false)
		}
	}
	if err != nil || hears || person.apps == nil || !wanted.Removed {
		return hears, err
	}
	// An app's file gone from who sees apps' files: their screen looks again.
	app, err := placeOfChanged(ctx, db, id)
	if err != nil || app == "" {
		return false, err
	}
	stands, err := api.appStandsOf(ctx, person.apps, app, person.UserID)
	return err == nil && (stands.uses || stands.manages), err
}

// sawBefore says whether an item the person no longer sees is one they saw, so its
// removal is theirs to hear of: one they kept something of (wasVisible), in a
// folder they saw it leave (sawIn), or one a permission taken off it gave
// them (taken) — a shared drive's member taken off it, someone a folder was
// shared with by a group — whose open screens empty. One a link let them in to
// is theirs to hear of only as they came to it.
func (api *API) sawBefore(ctx context.Context, known *roles, id, left, taken string) bool {
	if api.wasVisible(ctx, known, id, false) || api.wasGiven(ctx, known.person, taken) {
		return true
	}
	// The folder it left never let them in to one whose access is limited.
	if left != "" && api.isLimited(ctx, id) {
		left = ""
	}
	return api.sawIn(ctx, known, left)
}

// sawIn says whether a person saw what was in a folder: they see the folder
// now, or saw it before it went for good. An item taken out of it, which they
// no longer see, is one they hear removed, opened by them or not.
func (api *API) sawIn(ctx context.Context, known *roles, folder string) bool {
	if folder == "" {
		return false
	}
	sees, err := known.sees(ctx, folder)
	return err == nil && sees || api.wasVisible(ctx, known, folder, false)
}

// ignoring is err, nil where it is the one expected.
func ignoring(err, expected error) error {
	if errors.Is(err, expected) {
		return nil
	}
	return err
}

// item says whether an item the person may see is among them.
func (wanted changesWanted) item(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if item.Drive.Valid {
		return wanted.Shared && !wanted.Mine && (wanted.Drive == "" || wanted.Drive == item.Drive.String), nil
	}
	if wanted.Drive != "" {
		return false, nil
	}
	if !wanted.Mine {
		return true, nil
	}
	return holdsFolder(ctx, q, person.rootFolderID, item.ID)
}

// placeOfChanged is the app whose place an item is in, or was as it was
// deleted for good; "" for any other.
func placeOfChanged(ctx context.Context, q querier, id string) (string, error) {
	in, err := idsOf(ctx, q, `SELECT d.app_id FROM (SELECT drive_id FROM files WHERE id = ?1 UNION ALL SELECT drive_id FROM purged_files WHERE id = ?1) f
		JOIN drives d ON d.id = f.drive_id WHERE d.app_id IS NOT NULL LIMIT 1`, id)
	return strings.Join(in, ""), err
}

// gone says whether an item deleted for good, or out of the person's sight, is.
// One of an app's place was never theirs to see here.
func (wanted changesWanted) gone(ctx context.Context, q querier, id string) (bool, error) {
	if app, err := placeOfChanged(ctx, q, id); err != nil || app != "" {
		return false, err
	}
	var drive sql.NullString
	err := q.QueryRowContext(ctx, `SELECT drive_id FROM files WHERE id = ? UNION ALL SELECT drive_id FROM purged_files WHERE id = ? LIMIT 1`, id, id).Scan(&drive)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if drive.Valid {
		return wanted.Shared && !wanted.Mine && (wanted.Drive == "" || wanted.Drive == drive.String), nil
	}
	return wanted.Drive == "", nil
}

// wasVisible says whether an item the person can't see now is one they saw
// before, so its removal is theirs to hear of: one they kept something of —
// they opened, changed, starred or were given it — or, deleted for good, one
// that was theirs or open to them, itself or by a folder it was in, for as
// long as the drive keeps what it was. One that was open to them by the
// organization's or a target audience's link alone counts where linked is set,
// for who asks by that link.
func (api *API) wasVisible(ctx context.Context, known *roles, fileID string, linked bool) bool {
	db, person, domains := api.store.DB(), known.person, "[]"
	if linked {
		var err error
		if domains, err = api.domainsOf(ctx, person); err != nil {
			return false
		}
	}
	for id, depth := fileID, 0; id != "" && depth <= folderDepth+1; depth++ {
		var had bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_user_state WHERE file_id = ?1 AND user_id = ?2) OR
			EXISTS (SELECT 1 FROM purged_rows WHERE file_id = ?1 AND source = 'file_user_state' AND json_extract(kept, '$.user_id') = ?2) OR
			EXISTS (SELECT 1 FROM purged_permissions WHERE file_id = ?1 AND (user_id = ?2 OR type = 'domain' AND domain IN (SELECT value FROM json_each(?3))))`,
			id, person.UserID, domains).Scan(&had); err != nil || had {
			return had
		}
		var owner, parent sql.NullString
		var closed bool
		err := db.QueryRowContext(ctx, `SELECT owner_id, parent_id, inherited_permissions_disabled FROM purged_files WHERE id = ?`, id).
			Scan(&owner, &parent, &closed)
		if errors.Is(err, sql.ErrNoRows) && depth > 0 {
			// The folder it was in is still there.
			if linked {
				held, err := known.on(ctx, id)
				return err == nil && held.role != ""
			}
			sees, err := known.sees(ctx, id)
			return err == nil && sees
		}
		if err != nil || owner.String == person.UserID {
			return err == nil
		}
		if closed {
			return false
		}
		id = parent.String
	}
	return false
}

// nextChange is the number the next change to the drive will have.
func (api *API) nextChange(ctx context.Context) (int64, error) {
	var last sql.NullInt64
	err := api.store.DB().QueryRowContext(ctx, `SELECT MAX(change_id) FROM changes`).Scan(&last)
	return last.Int64 + 1, err
}
