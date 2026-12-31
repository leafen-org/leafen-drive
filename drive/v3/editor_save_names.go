package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// A save may be taken and its answer lost on the way back: the network gone in
// that moment, a proxy given up, the server ended. The editor then has the
// version from before that save, and what it saves next is over one that is the
// file's newest no more — by its own doing, no one else's. So an editor names
// its saves (X-Leafen-Save), by itself and in their order (one of its openings
// of the file, a dot, and which save of it this is), a version keeps the name
// of the save that made it (revisions.save_name), and a save says which saves
// that were never answered its content has in it too, made on other pages
// before it (X-Leafen-Unheard).
//
// A newest version of one of those is saved over as the version the content
// grew from. Any other isn't: one with no name — uploaded, written by an agent,
// a version gone back to, one from before names were kept —, one of another
// opening, the same person's in another tab too, one of a later save than this,
// which this one came after, late, and one another person made, by whatever
// name.
const (
	saveNameHeader  = "X-Leafen-Save"
	unheardHeader   = "X-Leafen-Unheard"
	longestSaveName = 64
	// mostUnheard is how many saves on other pages one may name: a page each,
	// of those that closed one after another with nothing answered.
	mostUnheard = 32
)

// saveNameOf is the name a save goes by, "" for none, or for one too long to keep.
func saveNameOf(header http.Header) string {
	if name := header.Get(saveNameHeader); len(name) <= longestSaveName {
		return name
	}
	return ""
}

// ownNewest says whether the file's newest version is one the person's own
// editor made that this save's content has in it.
func ownNewest(ctx context.Context, q querier, person member, item *file, header http.Header) (bool, error) {
	var made string
	err := q.QueryRowContext(ctx, `SELECT save_name FROM revisions WHERE id = ? AND last_modifying_user_id = ? AND save_name <> ''`,
		item.HeadRevision, person.UserID).Scan(&made)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	names := strings.SplitN(header.Get(unheardHeader), ",", mostUnheard+1)
	for _, name := range append(names[:min(len(names), mostUnheard)], saveNameOf(header)) {
		if hasIn(strings.TrimSpace(name), made) {
			return true, nil
		}
	}
	return false, nil
}

// SavedIn is the newest of the file's versions that has in it what the
// person's own save of that name wrote: the one it made, or one that a later
// save of the same opening did, "" for none. A page closed in the moment a save
// of it was on its way may leave the one before that on its device: sent again,
// that is over a newer version, and nothing of it is missing there.
func (api *API) SavedIn(ctx context.Context, token, fileID, save string) (string, error) {
	db := api.store.DB()
	person, item, _, err := api.editorPerson(ctx, db, token, fileID)
	if err != nil {
		return "", err
	}
	opening, _, ok := nthSave(save)
	if !ok || len(save) > longestSaveName {
		return "", nil
	}
	rows, err := db.QueryContext(ctx, `SELECT id, save_name FROM revisions WHERE file_id = ? AND last_modifying_user_id = ?
		AND substr(save_name, 1, ?) = ? ORDER BY received_time DESC, rowid DESC`, item.ID, person.UserID, len(opening)+1, opening+".")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var version, made string
		if err := rows.Scan(&version, &made); err != nil {
			return "", err
		}
		if hasIn(made, save) {
			return version, nil
		}
	}
	return "", rows.Err()
}

// hasIn says whether what a save by one name wrote has in it what one by the
// other did: the same save, or one before it of the same opening.
func hasIn(name, made string) bool {
	if name == made {
		return true
	}
	opening, nth, ok := nthSave(name)
	of, before, named := nthSave(made)
	return ok && named && opening == of && before < nth
}

func nthSave(name string) (opening string, nth uint64, ok bool) {
	at := strings.LastIndexByte(name, '.')
	if at < 1 {
		return "", 0, false
	}
	nth, err := strconv.ParseUint(name[at+1:], 10, 32)
	return name[:at], nth, err == nil
}
