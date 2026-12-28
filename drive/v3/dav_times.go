package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A file keeps when it was last changed on the computer it comes from, as the
// drive's screens and API say it (modifiedTime): a program that writes into the
// drive's folder says it beside the content (X-OC-Mtime: ownCloud's and
// Nextcloud's clients, rclone) or right after it, as a property of the file
// (Windows). Without it a folder copied in looks changed today, all of it.

// davChangedNames are the properties that say it.
var davChangedNames = map[string]bool{"Win32LastModifiedTime": true, "getlastmodified": true, "lastmodified": true}

// clientChanged reads such a time, in seconds since 1970 or as HTTP writes one;
// "" for none, one from before 1970, as a computer that has none for a file says
// it, or one more than a day ahead of the server's clock.
func clientChanged(given string) string {
	given = strings.TrimSpace(given)
	at, err := http.ParseTime(given)
	if err != nil {
		seconds, err := strconv.ParseFloat(given, 64)
		if err != nil || seconds != seconds || seconds > 1<<40 {
			return ""
		}
		at = time.UnixMilli(int64(seconds * 1000))
	}
	if at.Unix() <= 0 || at.After(time.Now().Add(24*time.Hour)) {
		return ""
	}
	return at.UTC().Format(timeLayout)
}

// contentChangedAt says when the content each entry's file has now was changed:
// what a sync tool that goes by time copies a file again for. The file's own
// time moves with a share, a name or a comment too, whose content is the same;
// a time given for the file alone, before this was kept, is the earlier one.
func contentChangedAt(ctx context.Context, q querier, entries []davEntry) (map[string]string, error) {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.item != nil {
			ids = append(ids, entry.item.ID)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT f.id, MIN(f.modified_time, r.modified_time) FROM json_each(?) j
		CROSS JOIN files f ON f.id = j.value CROSS JOIN revisions r ON r.id = f.head_revision_id`, listed(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	times := map[string]string{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		times[id] = at
	}
	return times, rows.Err()
}

// contentTakenAt is when the content an item has now came in, which an editor
// that goes by time knows its content by: no share, name or comment moves it,
// and no two contents have the same, as two a client dates may. An item with
// no content yet has had none since it was made.
func contentTakenAt(ctx context.Context, q querier, item *file) (string, error) {
	at := item.Created
	err := q.QueryRowContext(ctx, `SELECT received_time FROM revisions WHERE id = ?`, item.HeadRevision).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return at, err
}

// davChanged keeps the time on the file a client says it of. It is the client's
// word after a write already taken: where it can't be kept, the file stays as it
// was written. A locked one takes no write, and keeps its time with its content.
func (api *API) davChanged(ctx context.Context, person member, segments []string, changed string) {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	node, found, err := api.davResolve(ctx, tx, person, segments)
	if err != nil || !found || node.collection() || lockStands(ctx, tx, node.item) != nil {
		return
	}
	wanted := metadata{fileChangeWire: fileChangeWire{ModifiedTime: &changed}}
	if api.applyUpdate(ctx, tx, person, node.item, node.role, wanted, "", "", nil) == nil {
		_ = tx.Commit()
	}
}
