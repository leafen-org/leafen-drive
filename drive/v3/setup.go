package v3

import (
	"context"
	"encoding/json"
	"slices"
	"time"
)

// The guide to setting the drive up, over a person's Home and My Drive: the
// steps they did, those they closed without doing them, and how they have it
// shown. It is kept with the account, so it goes on from where they left it on
// another computer.

// setupSteps are the guide's steps, by the names the screens give them.
var setupSteps = []string{"import", "share", "shared-drive", "office"}

// setupKept is the guide as the person's row keeps it: "" for one who did
// nothing with it.
func setupKept(kept string) setupWire {
	guide := setupWire{}
	if kept != "" {
		_ = json.Unmarshal([]byte(kept), &guide)
	}
	guide.Done, guide.Closed = ordered(guide.Done), ordered(guide.Closed)
	return guide
}

// ordered are the steps among those named, each once, in the guide's order.
func ordered(named []string) []string {
	return slices.DeleteFunc(slices.Clone(setupSteps), func(step string) bool { return !slices.Contains(named, step) })
}

// changeSetup keeps what a change says of the person's guide. Steps are added
// to those done or closed before, by this screen or another, and none is taken
// back.
func (api *API) changeSetup(ctx context.Context, userID string, wanted setupChangeWire) error {
	for _, step := range slices.Concat(wanted.Done, wanted.Closed) {
		if !slices.Contains(setupSteps, step) {
			return invalid("Invalid value: " + step)
		}
	}
	if wanted.LaterTime != nil && *wanted.LaterTime != "" {
		later, err := time.Parse(time.RFC3339, *wanted.LaterTime)
		if err != nil {
			return invalid("Invalid value: " + *wanted.LaterTime)
		}
		*wanted.LaterTime = later.UTC().Format(timeLayout)
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kept string
	if err := tx.QueryRowContext(ctx, `SELECT setup FROM user_settings WHERE user_id = ?`, userID).Scan(&kept); err != nil {
		return err
	}
	guide := setupKept(kept)
	guide.Done, guide.Closed = ordered(append(guide.Done, wanted.Done...)), ordered(append(guide.Closed, wanted.Closed...))
	if wanted.LaterTime != nil {
		guide.LaterTime = *wanted.LaterTime
	}
	if wanted.Hidden != nil {
		guide.Hidden = *wanted.Hidden
	}
	if wanted.Short != nil {
		guide.Short = *wanted.Short
	}
	text, err := json.Marshal(guide)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE user_settings SET setup = ?, modified_time = ? WHERE user_id = ?`, string(text), Now(), userID); err != nil {
		return err
	}
	return tx.Commit()
}
