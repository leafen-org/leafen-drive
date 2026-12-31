package v3

import (
	"context"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/keptroom"
)

// Deleting on a full disk. What is deleted for good is written once more
// before it goes, kept for the administrator to bring back (purgeOne), so it
// needs room of its own: the server keeps some for whatever deletes
// (internal/keptroom), and the drive's deleting goes in small steps while the
// disk is short, the log put in the file between them, so that the room is
// enough for however much there is to delete.

// deletingMuch says that something with all it holds is deleted for good until
// done: with the kept room, and, on a disk that is short, before the search lets
// go of its words, which takes more room than the deletion itself.
func (api *API) deletingMuch() (done func()) {
	given := keptroom.MakingRoom()
	api.deleting.Add(1)
	return func() {
		api.deleting.Add(-1)
		given()
		api.indexSoon()
	}
}

// searchWaits says whether the search's index waits, on a disk that is short: for
// a deletion, whose end brings the index up to date (deletingMuch), and for the
// room lent to one, or to the server's start, to be taken back. It writes more
// than a deletion does, and took all of that room as a server cut off in the
// middle of one started again; the next change or search has it go on.
func (api *API) searchWaits() bool {
	return (api.deleting.Load() > 0 || keptroom.Lent()) && keptroom.Short()
}

// arriving has what the drive writes of a person as they come — a member the
// first time, their new name or address — use the kept room as well: an
// administrator who comes to make room may never have been here.
func arriving() (done func()) { return keptroom.MakingRoom() }

// makingRoom has a request that deletes something, as its route's method says,
// use the kept room.
func makingRoom(pattern string, method func(http.ResponseWriter, *http.Request, member)) func(http.ResponseWriter, *http.Request, member) {
	if !strings.HasPrefix(pattern, http.MethodDelete+" ") {
		return method
	}
	return func(response http.ResponseWriter, request *http.Request, person member) {
		defer keptroom.MakingRoom()()
		method(response, request, person)
	}
}

// smaller has the next turn take half of one the disk had no room for, once
// what that one took of the disk for the log is given back, and says whether
// there is less to take: a turn that failed kept nothing.
func (p *pace) smaller(ctx context.Context, err error) bool {
	if !keptroom.Full(err) || p.turn <= 1 {
		return false
	}
	p.turn /= 2
	p.least, p.most = min(p.least, p.turn), p.turn
	p.db.EmptyLog(ctx)
	return true
}

// turnText is how many bytes of files' words a turn that deletes them for good
// takes on a disk that is short: each is written twice, in the log and where it
// is kept, before its first place is anyone's.
const turnText = 4 << 20

// lightTurn is how many of ids, from their end, a turn takes on a disk that is
// short, one at the least.
func lightTurn(ctx context.Context, q querier, ids []string) (int, error) {
	if !keptroom.Short() {
		return len(ids), nil
	}
	rows, err := q.QueryContext(ctx, `SELECT COALESCE(octet_length(t.text), 0) FROM json_each(?) j LEFT JOIN file_texts t ON t.file_id = j.value
		ORDER BY j.key DESC`, listed(ids))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	taken, bytes := 0, int64(0)
	for rows.Next() {
		var words int64
		if err := rows.Scan(&words); err != nil {
			return 0, err
		}
		if bytes += words; bytes > turnText && taken > 0 {
			break
		}
		taken++
	}
	return max(taken, 1), rows.Err()
}
