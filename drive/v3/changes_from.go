package v3

import (
	"context"
	"strconv"
	"strings"
)

// Where a client reads the change log on from, and what it reads there.

// changeAt is a place in the change log: the change to read on from and,
// where a page ended among the items one is read as, the last of those told.
type changeAt struct {
	id    int64
	after string
}

// changeAfter parts the two in a page token.
const changeAfter = "~"

// token is the place as a page token: a number, and an item after it where
// there is one.
func (at changeAt) token() string {
	if at.after == "" {
		return strconv.FormatInt(at.id, 10)
	}
	return strconv.FormatInt(at.id, 10) + changeAfter + at.after
}

// changeAtOf reads a page token; false for one the drive didn't give.
func changeAtOf(token string) (changeAt, bool) {
	number, after, _ := strings.Cut(token, changeAfter)
	id, err := strconv.ParseInt(number, 10, 64)
	return changeAt{id: id, after: after}, err == nil && id > 0
}

// changeRow is a change as the log keeps it: what it is of, "" for nothing,
// the folder a move took it out of, and whom a permission taken off it reached.
type changeRow struct {
	id                            int64
	kind, item, when, left, taken string
}

// changesNext is where the next page starts, or, with no more of them, where
// to read from next time.
type changesNext struct {
	at   changeAt
	more bool
}

// changesFrom reads a page of the changes for a person. One of a group they
// came into or left is read as each item shared with it, what they left taken
// from them (groups_follow.go); those of others are none of theirs. One of a
// folder they aren't told of is read as each item they came to in it
// (toldInside). One of
// these items they aren't told of isn't among them: a page token names the
// last item of its page.
func (api *API) changesFrom(ctx context.Context, known *roles, from changeAt, size int) ([]changeRow, changesNext, error) {
	q, person := known.q, known.person
	// Read before the changes are: those before it are all among them, so the
	// next time starts there at least, past others' that aren't read. A change
	// written while the page was read is not past it, unless it is read too.
	newest, err := api.nextChange(ctx)
	if err != nil {
		return nil, changesNext{}, err
	}
	rows, err := q.QueryContext(ctx, `SELECT change_id, change_type, COALESCE(file_id, drive_id, ''), time, COALESCE(left_parent, ''), COALESCE(taken_from, ''),
		COALESCE(group_id, ''), removed FROM changes WHERE change_id >= ? AND (member_id IS NULL OR member_id = ?) ORDER BY change_id LIMIT ?`,
		from.id, person.UserID, size+1)
	if err != nil {
		return nil, changesNext{}, err
	}
	type kept struct {
		changeRow
		group string
		gone  bool
	}
	var read []kept
	for rows.Next() {
		var row kept
		if err := rows.Scan(&row.id, &row.kind, &row.item, &row.when, &row.left, &row.taken, &row.group, &row.gone); err != nil {
			rows.Close()
			return nil, changesNext{}, err
		}
		read = append(read, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, changesNext{}, err
	}
	var entries []changeRow
	for _, row := range read {
		if len(entries) > size {
			break
		}
		after := ""
		if row.id == from.id {
			after = from.after
		}
		if row.group == "" {
			var inside []string
			if row.kind == "file" {
				if inside, err = known.toldInside(ctx, row.item, row.left, row.taken); err != nil {
					return nil, changesNext{}, err
				}
			}
			if len(inside) == 0 {
				entries = append(entries, row.changeRow)
				continue
			}
			row.left, row.taken = "", ""
			for _, item := range inside {
				if item > after && len(entries) <= size {
					row.item = item
					entries = append(entries, row.changeRow)
				}
			}
			continue
		}
		// What was shared with it after they left it was never theirs.
		until := ""
		if row.gone {
			until = row.when
		}
		items, err := known.groupItemsToldOf(ctx, row.group, until, after, size+1-len(entries))
		if err != nil {
			return nil, changesNext{}, err
		}
		for _, item := range items {
			row.item = item.id
			// What a target audience's link let them in to was never given to them.
			switch {
			case row.gone && item.linked:
				row.taken = takenFromDomain
			case row.gone:
				row.taken = "user:" + person.UserID
			}
			entries = append(entries, row.changeRow)
		}
	}
	if len(entries) > size {
		last, next := entries[size-1], changeAt{id: entries[size].id}
		if next.id == last.id {
			next.after = last.item
		}
		return entries[:size], changesNext{at: next, more: true}, nil
	}
	if len(read) > size {
		return entries, changesNext{at: changeAt{id: read[size].id + 1}, more: true}, nil
	}
	next := max(from.id, newest)
	if len(read) > 0 {
		next = max(next, read[len(read)-1].id+1)
	}
	return entries, changesNext{at: changeAt{id: next}}, nil
}
