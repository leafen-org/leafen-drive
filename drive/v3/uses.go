package v3

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
)

// Uses says whether the drive holds something for an account that may open
// it: one that has opened it, as its line of the server's services counts its
// people, or that something is shared with by name and that hasn't come for
// it yet, at an address the server has proven its own too. The drive turned
// off for the person holds nothing for them; what everyone, a group or a link
// opens is no one person's, and doesn't count.
func (api *API) Uses(ctx context.Context, userID string) (bool, error) {
	var refused *apiError
	if err := api.serviceAllows(ctx, userID, false); errors.As(err, &refused) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	// A share stands until its time, on an item out of the trash or a drive that is there.
	const stands = `type = 'user' AND (expiration_time IS NULL OR expiration_time > ?)
		AND (EXISTS (SELECT 1 FROM files WHERE files.id = permissions.file_id AND files.trashed = 0)
			OR EXISTS (SELECT 1 FROM drives WHERE drives.id = permissions.drive_id AND drives.deleted_time IS NULL))`
	var uses bool
	now := Now()
	err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE user_id = ? AND left_time IS NULL)
		OR EXISTS (SELECT 1 FROM permissions WHERE user_id = ? AND `+stands+`)`, userID, userID, now).Scan(&uses)
	if err != nil || uses || api.checks.Accounts == nil {
		return uses, err
	}
	found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil || len(found) == 0 || found[0].Email == "" {
		return false, err
	}
	if owner, proven, err := api.accountOf(ctx, found[0].Email); err != nil || !proven || owner != userID {
		return false, err
	}
	err = api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions
		WHERE user_id IS NULL AND `+waitingAddress+` AND `+stands+`)`, found[0].Email, now).Scan(&uses)
	return uses, err
}
