package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
)

// roomBeforeUpload refuses, before any of its bytes are read, an upload
// whose declared size can't fit the storage limit it would count against,
// as the Drive API does (storageQuotaExceeded) — or, whatever its size, one the
// person may not make: a new file for a folder they may not add to, or from
// someone the organization doesn't let make any; new content for a file they
// may not edit. A new file counts against the person's limit, or the shared
// drive's its folder is in; a new version the file's, by what it adds. A size
// not declared (below zero) is left to the check after the bytes are in
// (roomFor), which still decides the rest. So is a new file for a folder that
// holds all it may, a locked file, which the same request may unlock, and
// changes kept apart sent again by the ID they were made by (leftBefore).
func (api *API) roomBeforeUpload(ctx context.Context, person member, fileID string, wanted fileChangeWire, declared int64) error {
	db := api.store.DB()
	var beside *file
	if fileID == "" {
		if err := api.mayMakeFiles(ctx, person.UserID); err != nil {
			return err
		}
		if wanted.ID != nil && wanted.LeafenEditsOf != "" {
			var there bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?)`, *wanted.ID).Scan(&there); err != nil || there {
				return err
			}
		}
		var err error
		if beside, _, err = api.heldBeside(ctx, db, person, wanted); err != nil {
			return err
		}
		if _, _, err := api.folderOf(ctx, db, person, beside, wanted.Parents); err != nil {
			return err
		}
	} else if _, _, err := api.find(ctx, db, person, fileID, "writer"); err != nil {
		return findRefusal(err, fileID)
	}
	if declared < 0 {
		return nil
	}
	var drive, owner sql.NullString
	added := declared
	if fileID != "" {
		var size sql.NullInt64
		err := db.QueryRowContext(ctx, `SELECT drive_id, owner_id, size FROM files WHERE id = ?`, fileID).Scan(&drive, &owner, &size)
		if errors.Is(err, sql.ErrNoRows) {
			// The write itself answers that the file isn't there.
			return nil
		}
		if err != nil {
			return err
		}
		added -= size.Int64
	} else {
		owner = sql.NullString{String: person.UserID, Valid: true}
		parent := person.rootFolderID
		switch {
		case beside != nil:
			owner, parent = beside.Owner, beside.Parent.String
		case len(wanted.Parents) > 0 && wanted.Parents[0] != "" && wanted.Parents[0] != "root":
			parent = wanted.Parents[0]
		}
		var top bool
		if err := db.QueryRowContext(ctx, `SELECT drive_id, parent_id IS NULL FROM files WHERE id = ?`, parent).Scan(&drive, &top); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if drive.Valid {
			owner = sql.NullString{}
		} else if !top {
			if err := api.crowd(ctx, db, parent, 0); err != nil {
				return err
			}
		}
	}
	short, err := api.shortBy(ctx, db, drive.String, owner.String, added)
	if err == nil && short > 0 {
		err = api.noRoom(ctx, db, person, drive.String, owner.String)
	}
	return err
}

// counted is a request body that says how much of it has been read: a
// multipart upload's media part is at most what's left of the body's length
// after the metadata (the reader may have read a little ahead of it, so this
// errs low and never refuses what fits).
type counted struct {
	io.Reader
	read int64
}

func (c *counted) Read(buffer []byte) (int, error) {
	n, err := c.Reader.Read(buffer)
	c.read += int64(n)
	return n, err
}
