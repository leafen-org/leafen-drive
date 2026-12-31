package v3

import (
	"context"
	"database/sql"
	"log"
	"slices"
	"time"

	"leafen.org/leafen/leafen-drive/drive/guarded"
)

// Letting go of what is kept after it was deleted for good: its records, the
// content no one else has, and that content's bytes.

// ofContent is an item with content of its own, which people count as a file.
const ofContent = `mime_type NOT IN ('` + FolderType + `', '` + ShortcutType + `')`

// noVersionHas is a content none of the versions there are points to, the
// deleted and the held ones and a matter's exports among them, and noContentHas
// a piece that is in no content.
const (
	noVersionHas = `NOT EXISTS (SELECT 1 FROM revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM purged_revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM vault_revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM vault_export_files r WHERE r.blob = 'c:' || contents.id AND r.blob <> '')`
	noContentHas = `NOT EXISTS (SELECT 1 FROM content_chunks p WHERE p.hash = chunks.hash)`
)

// forgetPurged lets go, for good, what was deleted more than 25 days ago,
// but for what is kept (goingOf).
func (api *API) forgetPurged(ctx context.Context, now time.Time) error {
	_, err := api.forget(ctx, now, `purged_time < ?`, now.Add(-driveKept).UTC().Format(timeLayout))
	return err
}

// forgotten is what a letting go let go of: how many files and shared drives,
// and the bytes of the content that was theirs alone.
type forgotten struct{ files, drives, bytes int64 }

// forget lets go of the items kept after they were deleted that a condition of
// purged_files names, with all that was kept beside them and the content that
// was theirs alone, unless a hold or a retention rule keeps them yet, asked in
// the write that lets go of each. The content's bytes go with the stored files'
// clean-up, or soon where someone waits for their room (letGoSoon).
func (api *API) forget(ctx context.Context, now time.Time, condition string, args ...any) (gone forgotten, err error) {
	var found []string
	var turn forgotten
	query, with := `SELECT id FROM purged_files WHERE `+condition+` AND `+notKept("purged_files.id")+` LIMIT ?`, append(slices.Clone(args), now.UTC().Format(timeLayout))
	err = api.inWritesTold(ctx, func(size int) (ids []string, err error) {
		found, err = idsOf(ctx, api.store.DB(), query, append(slices.Clone(with), size)...)
		return found, err
	}, func(tx *sql.Tx, _ string) error {
		going, err := api.goingOf(ctx, tx, found, now)
		if err != nil {
			return err
		}
		ids := listed(going)
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM purged_files WHERE id IN (SELECT value FROM json_each(?)) AND `+ofContent, ids).Scan(&turn.files); err != nil {
			return err
		}
		blobs, err := idsOf(ctx, tx, `SELECT DISTINCT blob FROM purged_revisions WHERE file_id IN (SELECT value FROM json_each(?)) AND blob <> ''`, ids)
		if err != nil {
			return err
		}
		if turn.bytes, err = bytesOfAlone(ctx, tx, `SELECT value FROM json_each(?)`, noItem, ids); err != nil {
			return err
		}
		if err := runOn(ctx, tx, ids, `DELETE FROM purged_revisions WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_permissions WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_rows WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_texts WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM owners_before WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM left_places WHERE folder_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_comment_replies WHERE comment_id IN (SELECT id FROM purged_comments WHERE file_id IN (SELECT value FROM json_each(?)))`,
			`DELETE FROM purged_comments WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_files WHERE id IN (SELECT value FROM json_each(?))`); err != nil {
			return err
		}
		return forgetContentsOf(ctx, tx, blobs, now)
	}, func() { gone.files, gone.bytes = gone.files+turn.files, gone.bytes+turn.bytes })
	return gone, err
}

// noItem is a query that names no item.
const noItem = `SELECT NULL WHERE 0`

// bytesOfAlone is what some items take of the stored files alone, those deleted
// for good that one query names and those there yet that another does, args the
// first's and then the second's: a piece another file, there or deleted, or a
// held version has too stays when they go.
func bytesOfAlone(ctx context.Context, q querier, purged, there string, args ...any) (bytes int64, err error) {
	err = q.QueryRowContext(ctx, `WITH going(id) AS MATERIALIZED (`+purged+`), leaving(id) AS MATERIALIZED (`+there+`),
		theirs(blob, size) AS MATERIALIZED (SELECT r.blob, MAX(r.size) FROM (
			SELECT p.blob, p.size FROM going JOIN purged_revisions p ON p.file_id = going.id
			UNION ALL SELECT v.blob, v.size FROM leaving JOIN revisions v ON v.file_id = leaving.id) r WHERE r.blob <> '' GROUP BY r.blob),
		gone(blob, size) AS MATERIALIZED (SELECT blob, size FROM theirs
			WHERE NOT EXISTS (SELECT 1 FROM revisions o WHERE o.blob = theirs.blob AND o.file_id NOT IN (SELECT id FROM leaving))
			AND NOT EXISTS (SELECT 1 FROM purged_revisions o WHERE o.blob = theirs.blob AND o.file_id NOT IN (SELECT id FROM going))
			AND NOT EXISTS (SELECT 1 FROM vault_revisions o WHERE o.blob = theirs.blob)
			AND NOT EXISTS (SELECT 1 FROM vault_export_files o WHERE o.blob = theirs.blob)),
		its(id) AS MATERIALIZED (SELECT substr(blob, 3) FROM gone WHERE blob LIKE 'c:%'),
		pieces(hash) AS MATERIALIZED (SELECT DISTINCT p.hash FROM its JOIN content_chunks p ON p.content_id = its.id)
		SELECT COALESCE((SELECT SUM(c.size) FROM pieces JOIN chunks c ON c.hash = pieces.hash WHERE NOT EXISTS
			(SELECT 1 FROM content_chunks o WHERE o.hash = pieces.hash AND o.content_id NOT IN (SELECT id FROM its))), 0)
			+ COALESCE((SELECT SUM(size) FROM gone WHERE blob NOT LIKE 'c:%'), 0)`, args...).Scan(&bytes)
	return bytes, err
}

// forgetContentsOf lets go of the contents, of those some versions pointed to,
// that none does any more, and of their pieces no other content has. A piece
// found just now for a content on its way in is left to the hour's walk
// (forgetContents).
func forgetContentsOf(ctx context.Context, tx *sql.Tx, blobs []string, now time.Time) error {
	of := listed(blobs)
	hashes, err := idsOf(ctx, tx, `SELECT DISTINCT p.hash FROM json_each(?) j JOIN contents ON contents.id = substr(j.value, 3)
		JOIN content_chunks p ON p.content_id = contents.id WHERE j.value LIKE 'c:%' AND `+noVersionHas, of)
	if err != nil || len(hashes) == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contents WHERE id IN (SELECT substr(value, 3) FROM json_each(?) WHERE value LIKE 'c:%') AND `+noVersionHas, of); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM chunks WHERE hash IN (SELECT value FROM json_each(?)) AND created_time < ? AND `+noContentHas,
		listed(slices.DeleteFunc(hashes, holding)), now.Add(-pieceYoung).UTC().Format(timeLayout))
	return err
}

// pieceYoung is how long a piece an upload found kept, its time made now's, may
// take to be held (holding).
const pieceYoung = 10 * time.Second

// letGoSoon has the bytes the drive's records let go of leave the disk soon,
// where someone waits for their room: in the hour's clean-up they would wait a
// day. While a backup reads the stored files it is asked again, and what was
// written just now a little later, as a record of it may be on its way; what
// is left then is the hour's.
func (api *API) letGoSoon() {
	if api.files == nil || !api.letting.CompareAndSwap(false, true) {
		return
	}
	guarded.Go("letting go of stored files", func() {
		defer api.letting.Store(false)
		ctx := context.Context(context.Background())
		if api.teller.opening != nil {
			ctx = api.teller.opening
		}
		for until := time.Now().Add(letGoFor); ctx.Err() == nil; {
			_, all, err := api.files.LetGo(ctx, time.Now().Add(-letGoYoung))
			if err != nil && ctx.Err() == nil {
				log.Printf("drive: stored files wait to be let go of: %v", err)
			}
			if all || time.Now().After(until) {
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(letGoAgain):
			}
		}
	})
}

const (
	letGoYoung = 5 * time.Minute
	letGoAgain = 20 * time.Second
	letGoFor   = 30 * time.Minute
)
