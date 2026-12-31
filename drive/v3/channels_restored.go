package v3

import (
	"context"
	"database/sql"
	"time"

	"leafen.org/leafen/internal/clockback"
)

// channelsRestored has the channels told nothing of what changed before the
// drive's data came back from a backup: a message that waited as the backup was
// made, or a change no channel was looked over for yet, was told then, as like
// as not, and what says so went with the rest — each address was told a second
// time (2026-12-30). What changes from then on is told. A standby that takes
// over, a server that moved and one whose restore was undone go on where the
// data stood.
func (api *API) channelsRestored(ctx context.Context, now time.Time) error {
	if api.checks.DataHistory == nil {
		return nil
	}
	history, err := api.checks.DataHistory(ctx)
	if err != nil {
		return err
	}
	last := history.OutsideSince("drive", func(at time.Time) bool { return clockback.Ahead(at, now) })
	if last.IsZero() {
		return nil
	}
	db, before := api.store.DB(), sql.NullInt64{}
	if err := db.QueryRowContext(ctx, `SELECT MAX(change_id) FROM changes WHERE time <= ?`, last.UTC().Format(timeLayout)).Scan(&before); err != nil || !before.Valid {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE channels SET number = number + (waiting <> ''), waiting = '', tries = 0, seen = ?1
		WHERE seen < ?1 OR seen = ?1 AND waiting <> ''`, before.Int64)
	return err
}
