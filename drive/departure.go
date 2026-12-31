package drive

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	v3 "leafen.org/leafen/leafen-drive/drive/v3"
)

// Departure is what the drive answers as the server deletes an account.
// While the person still owns files in My Drive, the account is kept: an
// administrator moves them to someone else first (the admin console's
// ownership transfer), so no file goes with the account; what they had put in
// the trash goes as the trash does, and a shared drive's files are the drive's:
// neither keeps it. One a legal matter's hold names is
// kept before all. Once the account goes, its name
// stays in the drive for the versions, activity and items it left — the
// person listed and suggested no more — and everything of the person's own —
// their access, workspaces, stars, settings, notices and editor sessions —
// goes, with what the family's directory keeps of them.
func (service *Service) Departure() account.Departure {
	return account.Departure{Keep: service.keep, KeepAtRest: keepAtRest, Leave: service.leave}
}

func (service *Service) keep(ctx context.Context, userID string) (account.Keep, error) {
	// While the drive's file isn't open, nobody can say what they own: the
	// account stays until it is.
	data, err := service.opened()
	if err != nil {
		return account.Kept, err
	}
	// A hold of a legal matter keeps whom it names, whatever they own.
	if !service.ready() {
		return account.Kept, errors.New("drive: its file isn't open")
	}
	held, err := service.api.HeldAccount(ctx, userID)
	if err != nil {
		return account.Kept, err
	}
	if held {
		return account.KeptForLegalHold, nil
	}
	return keptForFiles(ctx, data.DB(), userID)
}

// keepAtRest is keep while the drive is off, its file and the family's
// directory read as they lie.
func keepAtRest(ctx context.Context, rest account.Rest) (keep account.Keep, err error) {
	err = rest.File(Name, func(db *sql.DB) error {
		units := sync.OnceValues(func() ([]string, error) { return directory.UnitsAtRest(ctx, rest) })
		held, err := v3.HeldAtRest(ctx, db, rest.UserID, units)
		if held {
			keep = account.KeptForLegalHold
		}
		if err != nil || held {
			return err
		}
		keep, err = keptForFiles(ctx, db, rest.UserID)
		return err
	})
	return keep, err
}

// HoldsInForce are the legal holds in force in the drive's file, which the
// server asks of before all of it goes: as it resets.
func HoldsInForce(ctx context.Context, db *sql.DB, hold func(of, name string)) error {
	return v3.HoldsInForce(ctx, db, hold)
}

// keptForFiles keeps whoever still owns files in My Drive that aren't in the trash.
func keptForFiles(ctx context.Context, db interface {
	QueryRowContext(ctx context.Context, query string, arguments ...any) *sql.Row
}, userID string) (account.Keep, error) {
	var owns int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files f JOIN members m ON m.user_id = f.owner_id
		WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 0 AND f.id <> m.root_folder_id`, userID).Scan(&owns)
	if err != nil || owns == 0 {
		return account.Kept, err
	}
	// The refusal says how many and leads to the admin console's ownership transfer.
	return account.KeptForOwnership.Of(owns, "/drive/ac/drive/transferownership"), nil
}

func (service *Service) leave(ctx context.Context, departed account.Departed) error {
	data, err := service.opened()
	if err != nil {
		return err
	}
	// The retention rules of their units go on for what they had deleted: which
	// those were is kept before the directory forgets them.
	if err := v3.KeepUnits(ctx, data.DB(), service.config.Directory, departed.UserID); err != nil {
		return err
	}
	if err := service.config.Directory.Forget(ctx, departed.UserID); err != nil {
		return err
	}
	tx, err := data.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	statements := []string{
		`UPDATE members SET display_name = COALESCE(NULLIF(?, ''), display_name), left_time = COALESCE(left_time, ?) WHERE user_id = ?`,
		`DELETE FROM permissions WHERE type = 'user' AND user_id = ?`,
		`DELETE FROM place_viewers WHERE user_id = ?`,
		`DELETE FROM workspaces WHERE user_id = ?`,
		`DELETE FROM file_user_state WHERE user_id = ?`,
		`DELETE FROM drive_user_state WHERE user_id = ?`,
		`DELETE FROM user_settings WHERE user_id = ?`,
		`DELETE FROM default_apps WHERE user_id = ?`,
		`DELETE FROM group_people WHERE user_id = ?`,
		`DELETE FROM changes WHERE member_id = ?`,
		`DELETE FROM file_views WHERE user_id = ?`,
		`DELETE FROM file_views_hidden WHERE user_id = ?`,
		`DELETE FROM recent_searches WHERE user_id = ?`,
		`DELETE FROM label_uses WHERE user_id = ?`,
		`DELETE FROM comment_levels WHERE user_id = ?`,
		`DELETE FROM edit_levels WHERE user_id = ?`,
		`DELETE FROM notifications WHERE user_id = ?`,
		`DELETE FROM editor_tokens WHERE user_id = ?`,
		`DELETE FROM edits_to_leave WHERE user_id = ?`,
		`DELETE FROM editor_locks WHERE user_id = ?`,
		`DELETE FROM approval_reviewers WHERE reviewer_id = ?`,
		`DELETE FROM imports WHERE user_id = ?`,
	}
	for at, statement := range statements {
		args := []any{departed.UserID}
		if at == 0 {
			args = []any{departed.Name, v3.Now(), departed.UserID}
		}
		if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
