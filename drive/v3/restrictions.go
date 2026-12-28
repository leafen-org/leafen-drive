package v3

import (
	"context"
	"encoding/json"
)

// Locks, in Google's contentRestrictions: a read-only item's name, description
// and content stay as they are until an editor lifts the lock — or only its
// owner, when the owner set it so — and an approval may lock it too.

type restriction struct {
	ReadOnly        bool   `json:"readOnly"`
	Reason          string `json:"reason,omitempty"`
	User            string `json:"user,omitempty"`
	Time            string `json:"time,omitempty"`
	OwnerRestricted bool   `json:"ownerRestricted,omitempty"`
	System          bool   `json:"system,omitempty"`
}

func (item *file) restrictions() []restriction {
	if !item.Restrictions.Valid || item.Restrictions.String == "" {
		return nil
	}
	var list []restriction
	_ = json.Unmarshal([]byte(item.Restrictions.String), &list)
	return list
}

// locked says whether the item is read-only, and whether only its owner may
// lift that.
func (item *file) locked() (bool, bool) {
	for _, r := range item.restrictions() {
		if r.ReadOnly {
			return true, r.OwnerRestricted || r.System
		}
	}
	return false, false
}

// awaitsSigners says whether an item is under the lock of a request for
// signatures still open: neither lifted, nor under another asking for an
// approval of it, until the request ends.
func (item *file) awaitsSigners() bool {
	for _, r := range item.restrictions() {
		if r.ReadOnly && r.System {
			return true
		}
	}
	return false
}

func (r restriction) resource(person member) contentRestrictionWire {
	resource := contentRestrictionWire{ReadOnly: r.ReadOnly, Type: "globalContentRestriction",
		OwnerRestricted: r.OwnerRestricted, SystemRestricted: r.System, Reason: r.Reason, RestrictionTime: r.Time}
	if r.User != "" {
		resource.RestrictingUser = &restrictingUserWire{Kind: "drive#user", PermissionID: r.User, Me: r.User == person.UserID}
	}
	return resource
}

// lockStands refuses a change of what a lock keeps as it is: an item's name,
// description and type, its content, its versions and its comments. It is the one
// place every such change asks, whoever makes it and whichever way it comes —
// the API, an upload, an editor, a disk, an agent, a restore —, so that what
// was locked, approved or signed is what the item holds for as long as its
// lock stands. item is the item as the change found it, in the change's own
// transaction: the write that lifts the lock may change it at once, and the one
// that locks it may give it its last content.
//
// What the drive does by itself isn't asked: the versions that go by their age
// or their number are never the current one (pruneRevisions), and a file whose
// retention rules are over goes whole, as the administrators said it would.
func lockStands(ctx context.Context, q querier, item *file) error {
	if locked, _ := item.locked(); !locked {
		return nil
	}
	now := file{}
	if err := q.QueryRowContext(ctx, `SELECT content_restrictions FROM files WHERE id = ?`, item.ID).Scan(&now.Restrictions); err != nil {
		return err
	}
	if locked, _ := now.locked(); !locked {
		return nil
	}
	if now.awaitsSigners() {
		return errAwaitsSigners
	}
	return forbidden("fileLocked", "The file is locked; unlock it to change it.")
}

// errAwaitsSigners refuses a change of a file under the lock of a request for
// signatures still open, and of that lock.
var errAwaitsSigners = forbidden("signaturesAwaited", "The file is locked while its signatures are awaited; cancel the request to change it.")

// changesLocked says whether a write changes what a lock keeps beside the
// content: the name, the description, the type, and the region a workbook's
// numbers and days are read in, which a version has with its bytes.
func (wanted *metadata) changesLocked() bool {
	_, region := wanted.AppProperties[localeProperty]
	return region || wanted.Name != nil || wanted.Description != nil || wanted.MimeType != nil
}

// ownsLocks says whether a person holding role may set or lift a lock only
// an item's owner may: its owner, or in a shared drive, which owns its items,
// the drive's managers, as Google's ownerRestricted says.
func ownsLocks(item *file, role string) bool {
	return role == "owner" || item.Drive.Valid && role == "organizer"
}

// restrict sets or lifts an item's lock: an editor locks it, and lifts a
// lock unless only the owner may (ownsLocks) — the one an approval puts on as
// it is approved too.
func restrict(ctx context.Context, q querier, person member, item *file, role string, wanted []contentRestrictionChangeWire) error {
	if awaits, err := awaitsSignatures(ctx, q, item.ID); err != nil {
		return err
	} else if awaits {
		return errAwaitsSigners
	}
	locked, ownerOnly := item.locked()
	lock := false
	var next restriction
	for _, w := range wanted {
		if w.ReadOnly != nil && *w.ReadOnly {
			lock = true
			next = restriction{ReadOnly: true, Reason: w.Reason, User: person.UserID, Time: Now(), OwnerRestricted: w.OwnerRestricted}
		}
	}
	switch {
	case !atLeast(role, "writer"):
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	case lock && next.OwnerRestricted && !ownsLocks(item, role):
		return forbidden("insufficientFilePermissions", "Only the owner, or a shared drive's managers, can lock an item so that only they can unlock it.")
	case locked && ownerOnly && !ownsLocks(item, role):
		return forbidden("insufficientFilePermissions", "Only the owner, or a shared drive's managers, can change this item's lock.")
	}
	return setRestrictions(ctx, q, item.ID, lock, next)
}

// lockForApproval locks an item for an approval of it: before it is asked, or
// as the last reviewer approves. A lock only the item's owner may lift stays
// the one it has — a signed file's, or the owner's own —: an approval is asked by
// any editor, who gets no right to lift that lock by it.
func lockForApproval(ctx context.Context, q querier, item *file, r restriction) error {
	if locked, ownerOnly := item.locked(); locked && ownerOnly {
		return nil
	}
	return setRestrictions(ctx, q, item.ID, true, r)
}

func setRestrictions(ctx context.Context, q querier, id string, lock bool, r restriction) error {
	var value any
	if lock {
		text, err := json.Marshal([]restriction{r})
		if err != nil {
			return err
		}
		value = string(text)
	}
	_, err := q.ExecContext(ctx, `UPDATE files SET content_restrictions = ? WHERE id = ?`, value, id)
	return err
}
