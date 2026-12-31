package v3

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What of the drive goes to other Leafens by a link, and how what comes from
// one is brought in (internal/bringin): a file, or a folder and all in it that
// a link to it would open, as they are now. Of each item its name and its
// bytes go and nothing else — not who made it, its comments, its earlier
// versions nor who it is shared with —, so what is brought in is its new
// owner's as anything they upload is.
//
// The part is an archive with its entries stored (bring_in_part.go), made in
// bring_in_pack.go and brought in in bring_in_make.go.

const (
	// bringVersion is how a part is written now.
	bringVersion = 1
	// bringItemsMost is the most files and folders one part holds.
	bringItemsMost = 5000
)

// BringKinds are the kinds the drive has.
var BringKinds = []bringin.Kind{{ID: bringin.KindFiles, Version: bringVersion, Placed: true, Follows: true}}

// bringNeeds are the services a part of these files needs: the office for
// what its editors open.
func bringNeeds(documents bool) []bringin.Need {
	needs := []bringin.Need{{Service: "drive"}}
	if documents {
		needs = append(needs, bringin.Need{Service: "office"})
	}
	return needs
}

// Why a file isn't shared by a link or isn't brought in, by its code.
func bringRefusal(code string, why meant.Line) error {
	return &bringin.Refusal{Code: "LEAFEN_DRIVE_" + code, Why: why}
}

var (
	errTakeClosed    = bringRefusal("TAKE_CLOSED", meant.DriveTakeClosed)
	errTakeNotYours  = bringRefusal("TAKE_NOT_YOURS", meant.DriveTakeNotYours)
	errTakeKept      = bringRefusal("TAKE_KEPT", meant.DriveTakeKept)
	errTakeProtected = bringRefusal("TAKE_PROTECTED", meant.DriveTakeProtected)
	errTakeNothing   = bringRefusal("TAKE_NOTHING", meant.DriveTakeNothing)
	errTakeNoShape   = bringRefusal("TAKE_NO_SHAPE", meant.DriveTakeNoShape)
	errTakeGone      = bringRefusal("TAKE_GONE", meant.DriveTakeGone)
	errTakeTooMany   = bringRefusal("TAKE_TOO_MANY", meant.DriveTakeTooMany(bringItemsMost))

	errBringBroken   = bringRefusal("BRING_BROKEN", meant.DriveBringBroken)
	errBringNoPlace  = bringRefusal("BRING_NO_PLACE", meant.DriveBringNoPlace)
	errBringNoMaking = bringRefusal("BRING_NO_MAKING", meant.DriveBringNoMaking)
	errBringNoRoom   = bringRefusal("BRING_NO_ROOM", meant.DriveBringNoRoom)
	errBringTooDeep  = bringRefusal("BRING_TOO_DEEP", meant.DriveBringTooDeep)
	errBringTooMany  = bringRefusal("BRING_TOO_MANY", meant.DriveBringTooMany)
)

// ErrBringOff is asking it of a drive that is off, or whose file isn't open: it
// is asked again once that may have changed.
var ErrBringOff = errors.New("drive: it is off, or its file isn't open")

// bringer is who shares or brings in, held as the drive holds their own
// requests: nobody the organization keeps from it, by a key or an app either.
func (api *API) bringer(ctx context.Context, by account.Identity) (member, error) {
	if err := api.bringerAllowed(ctx, by); err != nil {
		return member{}, err
	}
	return api.join(ctx, by)
}

func (api *API) bringerAllowed(ctx context.Context, by account.Identity) error {
	err := api.serviceAllows(ctx, by.UserID, by.Key())
	if err == nil && by.App.ID != "" {
		err = api.appAllows(ctx, by.UserID, by.App.ID)
	}
	if refused := new(apiError); errors.As(err, &refused) {
		return errTakeClosed
	}
	return err
}

// bringerAlone is bringer for what goes on without them — a turn of bringing
// in, someone taking by their link —, asked again each time: they aren't seen
// in the drive by it, nor become one of its people.
func (api *API) bringerAlone(ctx context.Context, by account.Identity) (member, error) {
	err := api.bringerAllowed(ctx, by)
	if err != nil {
		return member{}, err
	}
	person, err := api.memberOf(ctx, by.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return person, errTakeClosed
	}
	return person, err
}

// whyNotBrought is a write's refusal as why nothing is brought in; an error
// that is none stays one, to be tried again.
func whyNotBrought(err error) error {
	status, reason := Refusal(err)
	switch {
	case err == nil || errors.As(err, new(*bringin.Refusal)):
		return err
	case errors.Is(err, errNotFound), errors.Is(err, errInsufficient), errors.Is(err, errAppManages):
		return errBringNoPlace
	case reason == storageFull:
		return errBringNoRoom
	case reason == "fileCreationDisabled":
		return errBringNoMaking
	case reason == "teamDriveHierarchyTooDeep", reason == "myDriveHierarchyDepthLimitExceeded":
		return errBringTooDeep
	case bringLimits[reason]:
		return errBringTooMany
	case status >= http.StatusBadRequest && status < http.StatusInternalServerError:
		return errBringNoPlace
	}
	return err
}

// bringLimits are the drive's refusals for how many items a folder, a shared
// drive or a person has.
var bringLimits = map[string]bool{"numChildrenInNonRootLimitExceeded": true, "teamDriveFileLimitExceeded": true, "activeItemCreationLimitExceeded": true}

// broughtID is the ID an item of a part has here: the same each time the part
// is brought in under one bringing in, so what was made is found again.
func broughtID(bringing string, part, item int) string {
	sum := sha256.Sum256([]byte("leafen.drive.brought\x00" + bringing + "\x00" + strconv.Itoa(part) + "\x00" + strconv.Itoa(item)))
	return base64.RawURLEncoding.EncodeToString(sum[:24])
}

// broughtFrom is what the origin_source of a brought item says.
func broughtFrom(bringing string) string { return "link:" + bringing }

// BringHeld are the things of a part that came in shut: files send nothing.
func BringHeld(context.Context, account.Identity, string, bringin.Brought) ([]bringin.Held, error) {
	return nil, nil
}

// BringOpen opens some of them, or shuts them again (Close): there are none.
func BringOpen(_ context.Context, _ account.Identity, _ string, _ bringin.Brought, held []string) error {
	if len(held) > 0 {
		return errTakeGone
	}
	return nil
}
