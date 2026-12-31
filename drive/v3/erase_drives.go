package v3

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"time"
)

// A deleted shared drive waits its 25 days as the files deleted for good do,
// with all it holds, and an administrator erases both together (erase.go). It
// goes whole or not at all: while anything in it is kept it stays as it is. It
// goes the one way there is, purgeDrives', which an erasing only has begin
// before the days are over.

// deletedDrive is a shared drive that was deleted.
type deletedDrive struct{ id, deleted string }

// mark names a drive as it was deleted that once: one brought back since and
// deleted again has another.
func (drive deletedDrive) mark() string {
	sum := sha256.Sum256([]byte(drive.id + "/" + drive.deleted))
	return base64.RawURLEncoding.EncodeToString(sum[:6])
}

// deletedDrives are the shared drives deleted and there yet, of an
// organization, or of all for "".
func deletedDrives(ctx context.Context, q querier, organization string) ([]deletedDrive, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, deleted_time FROM drives WHERE deleted_time IS NOT NULL AND app_id IS NULL
		AND (?1 = '' OR organization_id = ?1) ORDER BY deleted_time, id`, organization)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var drives []deletedDrive
	for rows.Next() {
		var one deletedDrive
		if err := rows.Scan(&one.id, &one.deleted); err != nil {
			return nil, err
		}
		drives = append(drives, one)
	}
	return drives, rows.Err()
}

// drivesOf are the deleted drives of those that were seen.
func (seen seenDeleted) drivesOf(ctx context.Context, q querier, person member) ([]deletedDrive, error) {
	drives, err := deletedDrives(ctx, q, person.organizationID)
	return slices.DeleteFunc(drives, func(drive deletedDrive) bool { return !slices.Contains(seen.drives, drive.mark()) }), err
}

// goingDrives are the IDs of those of some drives nothing in which is kept.
func (api *API) goingDrives(ctx context.Context, drives []deletedDrive, now time.Time) ([]string, error) {
	going := []string{}
	for _, drive := range drives {
		until, err := api.keptInDrive(ctx, drive.id, now)
		if err != nil {
			return nil, err
		}
		if !until.After(now) {
			going = append(going, drive.id)
		}
	}
	return going, nil
}

// bytesOfBoth is what some files deleted for good take of the stored files alone,
// and what some shared drives do with them gone.
func bytesOfBoth(ctx context.Context, q querier, files, drives []string) (ofFiles, ofDrives int64, err error) {
	const named = `SELECT value FROM json_each(?)`
	if ofFiles, err = bytesOfAlone(ctx, q, named, noItem, listed(files)); err != nil || len(drives) == 0 {
		return ofFiles, 0, err
	}
	both, err := bytesOfAlone(ctx, q, named, `SELECT f.id FROM json_each(?) j JOIN files f ON f.drive_id = j.value`, listed(files), listed(drives))
	return ofFiles, both - ofFiles, err
}

// erasingDrive is the name in upkeep_walks of a shared drive, by its ID in SQL,
// that began to be erased before its days were over: what is left of it goes on
// going in the hours after (purgeDrives), were the server stopped in the middle,
// and no one brings back a drive part of which is gone.
func erasingDrive(id string) string { return `'erasing drive ' || ` + id }

// beingErased says of a shared drive, by its ID in SQL, that it began to be erased.
func beingErased(id string) string {
	return `EXISTS (SELECT 1 FROM upkeep_walks w WHERE w.name = ` + erasingDrive(id) + `)`
}

// eraseDrives erases the shared drives that were seen, but for those something
// in which is kept and one brought back since, and says how many went, how many
// stay, and the bytes the disk gets back. Of two who ask at once the later waits
// and finds what the first left, so each drive is told of once.
func (api *API) eraseDrives(ctx context.Context, person member, seen seenDeleted, now time.Time) (gone forgotten, kept int64, err error) {
	api.erasingDrives.Lock()
	defer api.erasingDrives.Unlock()
	db := api.store.DB()
	drives, err := seen.drivesOf(ctx, db, person)
	if err != nil {
		return gone, 0, err
	}
	for _, drive := range drives {
		until, err := api.keptInDrive(ctx, drive.id, now)
		if err != nil {
			return gone, kept, err
		}
		if until.After(now) {
			kept++
			continue
		}
		began, err := db.ExecContext(ctx, `INSERT INTO upkeep_walks (name, at) SELECT `+erasingDrive("id")+`, ? FROM drives WHERE id = ? AND deleted_time = ?
			ON CONFLICT (name) DO UPDATE SET at = excluded.at`, now.UTC().Format(timeLayout), drive.id, drive.deleted)
		if err != nil {
			return gone, kept, err
		}
		if there, _ := began.RowsAffected(); there == 0 {
			continue
		}
		name := api.driveName(ctx, drive.id)
		left, err := api.purgeDrive(ctx, drive.id, now, func() {
			api.tellLog(ctx, "ERASE_SHARED_DRIVE", "SHARED_DRIVE_ID", drive.id, "SHARED_DRIVE_NAME", name)
		})
		gone.bytes += left.bytes
		if err != nil {
			return gone, kept, err
		}
		if left.whole {
			gone.drives++
		} else {
			kept++
		}
	}
	return gone, kept, nil
}

// notErasing forgets that a drive began to be erased: what is kept in it was
// found before anything went, so it may be brought back yet.
func notErasing(ctx context.Context, q querier, drive string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM upkeep_walks WHERE name = `+erasingDrive("?"), drive)
	return err
}
