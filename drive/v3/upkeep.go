package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"leafen.org/leafen/internal/keptroom"
)

// The parts of the hourly upkeep (Tend) that let go of what is past its
// time. Each finds what to let go by an index, a few at a time, and lets
// them go in a short write that checks them again, standing aside for
// people between two (pace): however much the drive holds, the hour's
// upkeep does what came due, and never keeps the drive's one connection
// from anyone.

// upkeepTurn and upkeepMost are how many items one write of the upkeep
// takes: the fewest while others wait for the drive, and the most alone.
const (
	upkeepTurn = 50
	upkeepMost = 800
)

// inWrites finds IDs a turn at a time and lets each turn's go in one write,
// until none is found.
func (api *API) inWrites(ctx context.Context, find func(size int) ([]string, error), letGo func(tx *sql.Tx, ids string) error) error {
	return api.inWritesTold(ctx, find, letGo, func() {})
}

// inWritesTold is inWrites that tells of each write once it is kept: on a disk
// that is full one that let go of everything fails yet, and is made again smaller.
func (api *API) inWritesTold(ctx context.Context, find func(size int) ([]string, error), letGo func(tx *sql.Tx, ids string) error, told func()) error {
	db := api.store.DB()
	turns := newPace(ctx, db, &api.requests, upkeepTurn, upkeepMost)
	for first := true; ; first = false {
		if !first {
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
		ids, err := find(turns.size())
		if err != nil || len(ids) == 0 {
			return err
		}
		if err := api.inWrite(ctx, func(tx *sql.Tx) error { return letGo(tx, listed(ids)) }); err == nil {
			told()
		} else if !turns.smaller(ctx, err) {
			return err
		}
	}
}

// inWrite is one write that lets go of something, on a full disk too.
func (api *API) inWrite(ctx context.Context, letGo func(tx *sql.Tx) error) error {
	defer keptroom.MakingRoom()()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := letGo(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// runOn runs statements that each take the IDs, as JSON, alone.
func runOn(ctx context.Context, tx *sql.Tx, ids string, statements ...string) error {
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement, ids); err != nil {
			return err
		}
	}
	return nil
}

// purgeDrives removes for good the shared drives deleted more than 25 days ago,
// and those that began to be erased before that (erase_drives.go), but for one
// something of which is kept (keptInDrive).
func (api *API) purgeDrives(ctx context.Context, now time.Time) error {
	db := api.store.DB()
	drives, err := idsOf(ctx, db, `SELECT id FROM drives WHERE deleted_time IS NOT NULL AND (deleted_time < ? OR `+beingErased("drives.id")+`) AND `+notKept("drives.id"),
		now.Add(-driveKept).UTC().Format(timeLayout), now.UTC().Format(timeLayout))
	if err != nil {
		return err
	}
	for _, drive := range drives {
		until, err := api.keptInDrive(ctx, drive, now)
		if err == nil && until.After(now) {
			err = keepFor(ctx, db, drive, until, now)
		} else if err == nil {
			_, err = api.purgeDrive(ctx, drive, now, func() {})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// purgedDrive is what the going of a shared drive came to: whether it went
// whole, and the bytes its content alone took.
type purgedDrive struct {
	whole bool
	bytes int64
}

// purgeDrive removes for good a deleted shared drive in which nothing is kept
// (keptInDrive), with all it held: the items from the deepest up, so no folder
// goes before what is in it, then what was kept of those deleted before, then
// the drive. The drive was kept its 25 days already, or an administrator erases
// it: what it held goes for good, not to be kept again. A hold placed or a rule
// made meanwhile stops it where it is (stillGoes): what is left stays, with the
// drive. begun is told once, when the first of it is gone.
func (api *API) purgeDrive(ctx context.Context, drive string, now time.Time, begun func()) (gone purgedDrive, err error) {
	db, began, bytes := api.store.DB(), false, int64(0)
	went := func() {
		gone.bytes += bytes
		if !began {
			began = true
			begun()
		}
	}
	err = api.inWritesTold(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT f.id FROM files f WHERE f.drive_id = ? AND NOT EXISTS (SELECT 1 FROM files c WHERE c.parent_id = f.id)
			LIMIT ?`, drive, size)
	}, func(tx *sql.Tx, ids string) error {
		if err := api.stillGoes(ctx, tx, ids, now); err != nil {
			return err
		}
		blobs, err := idsOf(ctx, tx, `SELECT DISTINCT blob FROM revisions WHERE file_id IN (SELECT value FROM json_each(?)) AND blob <> ''`, ids)
		if err != nil {
			return err
		}
		if bytes, err = bytesOfAlone(ctx, tx, noItem, `SELECT value FROM json_each(?)`, ids); err != nil {
			return err
		}
		if err := runOn(ctx, tx, ids,
			`INSERT INTO changes (change_type, file_id, removed, time) SELECT 'file', value, 1, '`+Now()+`' FROM json_each(?)`,
			`DELETE FROM owners_before WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM files WHERE id IN (SELECT value FROM json_each(?))`); err != nil {
			return err
		}
		return forgetContentsOf(ctx, tx, blobs, now)
	}, went)
	if errors.Is(err, errKeptNow) {
		if !began {
			return gone, notErasing(ctx, db, drive)
		}
		return gone, nil
	}
	if err != nil {
		return gone, err
	}
	before, err := api.forget(ctx, now, `drive_id = ?`, drive)
	gone.bytes += before.bytes
	if err != nil {
		return gone, err
	}
	// What forget left is kept: the drive stays with it.
	left := false
	err = api.inWrite(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE drive_id = ?1) OR EXISTS (SELECT 1 FROM purged_files WHERE drive_id = ?1)`,
			drive).Scan(&left); err != nil || left {
			return err
		}
		if err := notErasing(ctx, tx, drive); err != nil {
			return err
		}
		return runOn(ctx, tx, drive, `DELETE FROM permissions WHERE drive_id = ?`, `DELETE FROM drive_user_state WHERE drive_id = ?`,
			`DELETE FROM drives WHERE id = ?`)
	})
	if err != nil || left {
		return gone, err
	}
	gone.whole, bytes = true, 0
	went()
	return gone, nil
}

// pruneRevisions lets go of versions no longer kept: those a newer one
// replaced over thirty days ago, and those past the hundred newest, but never
// a file's current version, one kept forever, one with a name or the one
// published to the web. What someone sent an app has its thirty days however
// often the app writes over it (sentVersion). Their bytes
// go with the stored files' clean-up once nothing holds them.
//
// A file is looked at when a version of its may have come due
// (revisions_due): once another version comes, or one is no longer kept
// forever or loses its name, and then when the next of them will.
func (api *API) pruneRevisions(ctx context.Context, now time.Time) error {
	db, at := api.store.DB(), now.UTC().Format(timeLayout)
	cutoff := now.Add(-revisionKept).UTC().Format(timeLayout)
	// Counted from when the server took each version in, in the order it did:
	// a version a client sent with an old modifiedTime is still a new one.
	const replaced = `WITH of(file_id) AS (SELECT value FROM json_each(?1)), kept AS (SELECT r.id, r.file_id, r.keep_forever <> 0 OR r.name <> ''
				OR EXISTS (SELECT 1 FROM published_files p WHERE p.revision_id = r.id AND p.live = 1) AS stays,
			EXISTS (SELECT 1 FROM place_files w WHERE w.file_id = r.file_id AND ` + sentVersion + `) AS sent,
			LEAD(r.received_time) OVER (PARTITION BY r.file_id ORDER BY r.received_time, r.rowid) AS replaced,
			ROW_NUMBER() OVER (PARTITION BY r.file_id ORDER BY r.received_time DESC, r.rowid DESC) AS newest
			FROM of JOIN revisions r ON r.file_id = of.file_id) `
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT file_id FROM revisions_due WHERE due_time <= ? ORDER BY due_time LIMIT ?`, at, size)
	}, func(tx *sql.Tx, ids string) error {
		due, err := idsOf(ctx, tx, replaced+`SELECT k.id FROM kept k JOIN files f ON f.id = k.file_id
			WHERE k.stays = 0 AND k.id IS NOT f.head_revision_id AND (k.replaced < ?2 OR k.newest > ?3 AND NOT k.sent)`, ids, cutoff, revisionsKept)
		if err != nil {
			return err
		}
		if err := api.dropRevisions(ctx, tx, due, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM revisions_due WHERE file_id IN (SELECT value FROM json_each(?))`, ids); err != nil {
			return err
		}
		// What is left comes due thirty days after it was replaced.
		_, err = tx.ExecContext(ctx, replaced+`INSERT INTO revisions_due (file_id, due_time)
			SELECT k.file_id, strftime('%Y-%m-%dT%H:%M:%fZ', MIN(k.replaced), ?2) FROM kept k JOIN files f ON f.id = k.file_id
			WHERE k.stays = 0 AND k.id IS NOT f.head_revision_id AND k.replaced IS NOT NULL GROUP BY k.file_id`,
			ids, revisionKeptAfter)
		return err
	})
}

// revisionKeptAfter is revisionKept as SQLite adds it to a time, and a
// moment more, as a version goes once it is past it.
var revisionKeptAfter = fmt.Sprintf("+%d seconds", int64(revisionKept/time.Second)+1)

// walkTurn is how many records one read of forgetContents' walk looks at,
// and walkMost how many an hour's does.
const (
	walkTurn = 500
	walkMost = 100_000
)

// forgetContents lets go of the records no version points to any more: a
// content unpointed to a day after it was written, and a piece no content
// holds a day after it was last put; their bytes go with the stored files'
// clean-up once nothing holds them. It walks the records a stretch an hour,
// going on where the hour before stopped (upkeep_walks), so a drive of any
// size is gone round in time and no hour reads all of it.
func (api *API) forgetContents(ctx context.Context, now time.Time) error {
	before := now.Add(-24 * time.Hour).UTC().Format(timeLayout)
	if err := api.walk(ctx, "contents", "id", before, noVersionHas); err != nil {
		return err
	}
	return api.walk(ctx, "chunks", "hash", before, noContentHas)
}

// walk goes on over a table's records by their key, letting go of those
// written before a time that are unheld.
func (api *API) walk(ctx context.Context, table, key, before, unheld string) error {
	db := api.store.DB()
	var from string
	if err := db.QueryRowContext(ctx, `SELECT at FROM upkeep_walks WHERE name = ?`, table).Scan(&from); err != nil && err != sql.ErrNoRows {
		return err
	}
	turns := newPace(ctx, db, &api.requests, walkTurn, walkTurn)
	for looked := 0; looked < walkMost; looked += walkTurn {
		if looked > 0 {
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
		rows, err := db.QueryContext(ctx, `SELECT `+key+`, created_time < ? AND `+unheld+` FROM `+table+` WHERE `+key+` > ? ORDER BY `+key+` LIMIT ?`,
			before, from, walkTurn)
		if err != nil {
			return err
		}
		var gone []string
		count := 0
		for rows.Next() {
			var due bool
			if err := rows.Scan(&from, &due); err != nil {
				rows.Close()
				return err
			}
			if count++; due && !holding(from) {
				gone = append(gone, from)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(gone) > 0 {
			// Asked again as it goes: one found meanwhile for a new content is held.
			if _, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+key+` IN (SELECT value FROM json_each(?)) AND created_time < ? AND `+unheld,
				listed(gone), before); err != nil {
				return err
			}
		}
		ended := count < walkTurn
		if ended {
			from = ""
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO upkeep_walks (name, at) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET at = excluded.at`,
			table, from); err != nil {
			return err
		}
		if ended {
			return nil
		}
	}
	return nil
}
