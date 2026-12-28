package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

// A copy an editor asks for may be made and its answer lost on the way back,
// and the editor asks again: made anew, what it keeps apart stood in two
// copies beside the file. So Leafen's editors give a copy they suggest the
// name of the ID it is to have (X-Leafen-Copy), the same each time they ask
// for it, and one of that ID they made is gone on with: what is asked now is
// its next version, or no new one where it is as it was made.
const copyIDHeader = "X-Leafen-Copy"

// madeAlready is what a copy asked for by an ID is made as: over the one of
// that ID in the same folder, where the person made it and nobody else put
// anything in it since (role theirs on it), or a new file, by that ID where
// no file has it and by one of the drive's own (made "") where any other has.
func (api *API) madeAlready(ctx context.Context, tx *sql.Tx, person member, item *file, header http.Header) (id string, over *file, role string, err error) {
	id = header.Get(copyIDHeader)
	if !usable.MatchString(id) || id == item.ID {
		return "", nil, "", nil
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?)`, id).Scan(&taken); err != nil || !taken {
		return id, nil, "", err
	}
	over, role, err = api.find(ctx, tx, person, id, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, errAppManages) {
		return "", nil, "", nil
	}
	if err != nil {
		return "", nil, "", err
	}
	var another bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM revisions WHERE file_id = ? AND last_modifying_user_id IS NOT ?)`,
		id, person.UserID).Scan(&another); err != nil {
		return "", nil, "", err
	}
	lock, err := api.currentLock(ctx, tx, id, "")
	if err != nil {
		return "", nil, "", err
	}
	restricted, _ := over.locked()
	if another || lock != "" || restricted || over.Trashed || over.Parent != item.Parent || over.isFolder() || over.isShortcut() {
		return "", nil, "", nil
	}
	return id, over, role, nil
}
