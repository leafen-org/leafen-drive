package v3

import (
	"context"
	"encoding/json"
)

// SeenOutside says whether people outside the organization see who someone
// is, by name and photo: they open an item, by itself, by a folder above or
// by its drive, that the person owns, changed last, is given or commented on,
// or the item is one of someone's from outside.
func (api *API) SeenOutside(ctx context.Context, person string) (bool, error) {
	given, err := idsOf(ctx, api.store.DB(), `SELECT DISTINCT user_id FROM permissions WHERE type = 'user' AND COALESCE(user_id, '') != ''
		UNION SELECT DISTINCT owner_id FROM files WHERE COALESCE(owner_id, '') != ''`)
	if err != nil {
		return false, err
	}
	guests, err := api.directory.GuestsAmong(ctx, given)
	if err != nil {
		return false, err
	}
	// AnonymousID is whoever opens what is open to anyone.
	outside, err := json.Marshal(append(guests, AnonymousID))
	if err != nil {
		return false, err
	}
	seen := false
	err = api.store.DB().QueryRowContext(ctx, `WITH RECURSIVE
		outside(id) AS (SELECT value FROM json_each(?2)),
		opened(file_id, drive_id) AS (SELECT file_id, drive_id FROM permissions
			WHERE (type = 'anyone' OR type = 'user' AND (COALESCE(user_id, '') = '' OR user_id IN outside)) AND (expiration_time IS NULL OR expiration_time > ?3)),
		inside(id) AS (SELECT id FROM files WHERE owner_id IN outside OR id IN (SELECT file_id FROM opened) OR drive_id IN (SELECT drive_id FROM opened)
			UNION SELECT f.id FROM files AS f JOIN inside AS i ON f.parent_id = i.id)
		SELECT EXISTS (SELECT 1 FROM inside AS i JOIN files AS f ON f.id = i.id WHERE f.trashed = 0 AND (f.owner_id = ?1 OR f.last_modifying_user_id = ?1
			OR EXISTS (SELECT 1 FROM permissions AS p WHERE p.user_id = ?1 AND (p.file_id = f.id OR p.drive_id = f.drive_id))
			OR EXISTS (SELECT 1 FROM comments AS c WHERE c.file_id = f.id AND (c.author_id = ?1
				OR EXISTS (SELECT 1 FROM comment_replies AS r WHERE r.comment_id = c.id AND r.author_id = ?1)))))`,
		person, string(outside), Now()).Scan(&seen)
	return seen, err
}
