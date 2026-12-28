package v3

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// What someone changed in a file they may not take, and hadn't saved as they
// lost their access to it, is neither theirs to have nor to be lost: they
// leave it where the file is, with its owner. It is taken from who had the
// file open in an editor of Leafen's to change it, for as long as the token
// they had it open by would have let them save it, its window closed since or
// not, and once: whoever was taken out of a file puts nothing else among its
// owner's by this. What they send is the content alone — the new file's name,
// form and all beside it are the file's —, and they are shown nothing of it,
// nor of the file.

// cannotLeave refuses changes to a file held from being taken that their
// maker may not leave beside it either: they stay where they were made.
var cannotLeave = forbidden("cannotCopyFile", "This file can't be copied by the user.")

// errLeftBefore is a new file left with its owner already, sent again as the
// answer was lost.
var errLeftBefore = errors.New("v3: left with its owner before")

// mayLeave keeps that a person has a file open to change it, until its token
// runs out.
func mayLeave(ctx context.Context, q querier, fileID, userID string, until time.Time) error {
	_, _ = q.ExecContext(ctx, `DELETE FROM edits_to_leave WHERE expires_time < ?`, Now())
	_, err := q.ExecContext(ctx, `INSERT INTO edits_to_leave (file_id, user_id, expires_time) VALUES (?, ?, ?)
		ON CONFLICT (file_id, user_id) DO UPDATE SET expires_time = excluded.expires_time`, fileID, userID, until.UTC().Format(timeLayout))
	return err
}

// leftBeside is the file beside which someone who may no longer change it
// leaves what they changed (heldBeside, left), nil where that is a copy of
// their own, as of any file they might take as they changed it. A file gone
// for good holds nothing beside it: what was changed in it is no copy of
// theirs either where it was held, which its page alone still knows
// (LeafenEditsHeld). One the person never had open is to them as one that
// isn't there.
func (api *API) leftBeside(ctx context.Context, q querier, person member, wanted fileChangeWire) (*file, bool, error) {
	from, err := loadFile(ctx, q, person, wanted.LeafenEditsOf)
	had, writes := false, false
	if err == nil {
		err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_user_state WHERE file_id = ?1 AND user_id = ?2 AND viewed_by_me_time IS NOT NULL),
			EXISTS (SELECT 1 FROM edits_to_leave WHERE file_id = ?1 AND user_id = ?2 AND expires_time > ?3)`,
			from.ID, person.UserID, Now()).Scan(&had, &writes)
	} else if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	switch {
	case err != nil:
		return nil, false, err
	case !had && !writes:
		if wanted.LeafenEditsHeld {
			return nil, false, cannotLeave
		}
		return nil, false, nil
	case !officeKinds[from.MimeType] || mayTakeContent(from, "writer"):
		return nil, false, nil
	case !writes || !from.Parent.Valid || !fromAScreen(person):
		return nil, false, cannotLeave
	}
	return from, true, nil
}

// leave spends what lets a person leave their changes beside a file, and is
// the new file as the drive makes it: by the ID they give, and nothing else
// of what they say of it.
func leave(ctx context.Context, q querier, person member, beside *file, wanted metadata, body *content) (metadata, error) {
	if body == nil || !officeForm(body.head) {
		return metadata{}, cannotLeave
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM edits_to_leave WHERE file_id = ? AND user_id = ?`, beside.ID, person.UserID); err != nil {
		return metadata{}, err
	}
	kind := hangulForm(beside.MimeType, body.head)
	name, err := freeNameIn(ctx, q, beside.Parent, withEnding(beside.Name, kind))
	if err != nil {
		return metadata{}, err
	}
	body.mimeType, body.originalName = kind, name
	return metadata{unseen: true, madeOf: beside, fileChangeWire: fileChangeWire{ID: wanted.ID, Name: &name, MimeType: &kind, LeafenEditsOf: beside.ID}}, nil
}

// officeForm says whether a content starts as an editor's save does: a ZIP,
// or the compound file an HWP is.
func officeForm(head []byte) bool {
	return bytes.HasPrefix(head, []byte("PK\x03\x04")) || bytes.HasPrefix(head, []byte{0xd0, 0xcf, 0x11, 0xe0})
}

// leftBefore says whether the file of an ID holds what a person leaves again:
// of that content from them, and out of their reach.
func (api *API) leftBefore(ctx context.Context, q querier, person member, id string, body *content) (bool, error) {
	if body == nil {
		return false, nil
	}
	var same bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM revisions WHERE file_id = ? AND last_modifying_user_id = ? AND sha256_checksum = ?)`,
		id, person.UserID, body.sha256).Scan(&same); err != nil || !same {
		return false, err
	}
	_, _, err := api.find(ctx, q, person, id, "reader")
	if errors.Is(err, errNotFound) {
		return true, nil
	}
	return false, err
}

// answerNew answers a new item to who made it: its resource, or that it was
// left with its owner, where they may not see it.
func (api *API) answerNew(response http.ResponseWriter, request *http.Request, person member, id string, wanted metadata) {
	if wanted.LeafenEditsOf != "" {
		if _, _, err := api.find(request.Context(), api.store.DB(), person, id, "reader"); errors.Is(err, errNotFound) {
			answerLeft(response, id)
			return
		}
	}
	api.answerUpdated(response, request, person, id, wanted)
}

// answerLeft answers what was left with its owner, whatever fields are asked for.
func answerLeft(response http.ResponseWriter, id string) {
	writeJSON(response, http.StatusOK, fileLeftWire{Kind: "drive#file", ID: id, LeafenLeft: true})
}
