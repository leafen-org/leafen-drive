package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// placedIn is which of a file's versions a comment's anchor is a place in, as
// its r names it, or, where it says "head" or nothing, the one that was the
// newest as the comment was made. One with the same content as the newest is
// told as the newest: what an earlier version brought back holds, and what the
// file copied held as it was. "" is a comment on the whole of the file, or one
// older than every version kept.
func placedIn(ctx context.Context, q querier, row commentRow) (string, error) {
	var anchor struct {
		Version string `json:"r"`
	}
	if row.anchor == "" || json.Unmarshal([]byte(row.anchor), &anchor) != nil {
		return "", nil
	}
	version := anchor.Version
	if version == "" || version == "head" {
		err := q.QueryRowContext(ctx, `SELECT id FROM revisions WHERE file_id = ? AND received_time <= ?
			ORDER BY received_time DESC, rowid DESC LIMIT 1`, row.file, row.created).Scan(&version)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
	}
	var newest string
	err := q.QueryRowContext(ctx, `SELECT h.id FROM files f JOIN revisions h ON h.id = f.head_revision_id
		WHERE f.id = ?1 AND (h.id = ?2 OR EXISTS (SELECT 1 FROM revisions r WHERE r.id = ?2 AND r.size = h.size AND r.sha256_checksum = h.sha256_checksum))`,
		row.file, version).Scan(&newest)
	if errors.Is(err, sql.ErrNoRows) {
		return version, nil
	}
	return newest, err
}
