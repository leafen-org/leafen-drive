package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"leafen.org/leafen/leafen-drive/drive/store"
)

// errOnlyVersion refuses a file's only version asked to be deleted: a file
// keeps one at least.
var errOnlyVersion = &apiError{status: http.StatusBadRequest, reason: "cannotDeleteHeadRevision", message: "A file's only version can't be deleted."}

// headBack makes the version before the current one current when a person
// deletes the current one: the file's content, size and checksums become that
// version's, with its type and the region a workbook has in it where the two
// versions differ in them. It is an edit like any other: the file was changed
// by them now, its history says so, and every client hears of it.
func (api *API) headBack(ctx context.Context, tx *sql.Tx, person member, item *file, head string) error {
	var before, kind, wasKind, region, wasRegion string
	var size int64
	var md5, sha256 sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT b.id, b.size, b.md5_checksum, b.sha256_checksum, b.mime_type, b.locale, h.mime_type, h.locale
		FROM revisions h JOIN revisions b ON b.file_id = h.file_id AND b.id <> h.id WHERE h.id = ? AND h.file_id = ?
		ORDER BY b.received_time DESC, b.rowid DESC LIMIT 1`, head, item.ID).Scan(&before, &size, &md5, &sha256, &kind, &region, &wasKind, &wasRegion)
	if errors.Is(err, sql.ErrNoRows) {
		return errOnlyVersion
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE files SET head_revision_id = ?, size = ?, md5_checksum = ?, sha256_checksum = ? WHERE id = ?`,
		before, size, md5, sha256, item.ID); err != nil {
		return err
	}
	if kind != wasKind {
		// A Hangul file's name goes by which of the two forms it is.
		name := withEnding(item.Name, kind)
		if _, err := tx.ExecContext(ctx, `UPDATE files SET mime_type = ?, name = ?, name_key = ? WHERE id = ?`, kind, name, store.NameKey(name), item.ID); err != nil {
			return err
		}
		if name != item.Name {
			renamed := *item
			renamed.Name = name
			if err := api.record(ctx, tx, person, &renamed, "rename", map[string]any{"oldTitle": item.Name, "newTitle": name}); err != nil {
				return err
			}
		}
	}
	if region != wasRegion {
		merged, err := mergeProperties(item.AppProperties, (&content{locale: &region}).localeAmong(nil, item.AppProperties))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE files SET app_properties = ? WHERE id = ?`, merged, item.ID); err != nil {
			return err
		}
	}
	if err := api.record(ctx, tx, person, item, "edit", map[string]any{}); err != nil {
		return err
	}
	if err := modifiedNow(ctx, tx, person, item); err != nil {
		return err
	}
	if err := api.contentChanged(ctx, tx, item); err != nil {
		return err
	}
	return noteChange(ctx, tx, item.ID)
}
