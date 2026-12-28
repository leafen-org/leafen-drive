package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Which of the items a person may read they are told of when these change, in
// the changes list, by a notification channel and on their open screens: the
// ones that are theirs to come upon, as the lists have it (sight). An item
// open to whoever has its link — anyone's, or the organization's and a target
// audience's — is one they may read, and nobody told them of it: its ID is
// its link, so a change that named it would hand them the link itself. They
// hear of it once they came to it: once they opened it, or a folder above it
// that lets them in to it, and keep something of it since. What was given to
// them or a group they are in, what is in a shared drive they are a member of
// and what is in a folder of theirs they always hear of. A change of a folder
// that lets them in to something they came to in it, and that they never came
// to itself, they hear as one of that, and nothing of the folder (toldInside).
//
// This file is the one place that says so of an item. One a change took from
// them, which they heard of till then, they hear of as it goes (sawBefore,
// changes.go). An answer about an item tells which folder it is in by the same
// rule (tellsPlace).

// heard is the item a change names as the person hears of it, and their role
// on it: the item where they may read it, none where it is told removed; and
// whether the change is among those wanted and theirs to hear of at all, as
// it is where they were told of the item already. Whether they hear of it is
// asked before it is read: most changes on a server are others' own.
func (api *API) heard(ctx context.Context, known *roles, wanted changesWanted, change changeRow, already bool) (item *file, role string, hears bool, err error) {
	before := func() bool { return already || api.sawBefore(ctx, known, change.item, change.left, change.taken) }
	came, err := known.cameTo(ctx, change.item)
	if err != nil || !came && !before() {
		return nil, "", false, err
	}
	item, role, err = api.find(ctx, known.q, known.person, change.item, "reader")
	switch {
	case err == nil:
		hears, err = wanted.item(ctx, known.q, known.person, item)
		return item, role, hears, err
	case !errors.Is(err, errNotFound):
		return nil, "", false, err
	case !wanted.Removed || came && !before():
		return nil, "", false, nil
	}
	hears, err = wanted.gone(ctx, known.q, change.item)
	return nil, "", hears, err
}

// cameTo says whether an item was given to a person or come to by them:
// itself, or by a folder above it that lets them in to it now. Whether they
// may read the item itself is another question (on).
func (known *roles) cameTo(ctx context.Context, id string) (bool, error) {
	if came, asked := known.came[id]; asked {
		return came, nil
	}
	groups, err := known.api.groupsOf(ctx, known.q, known.person)
	if err != nil {
		return false, err
	}
	var parent, drive string
	var limited, came bool
	err = known.q.QueryRowContext(ctx, `SELECT COALESCE(f.parent_id, ''), COALESCE(f.drive_id, ''), f.inherited_permissions_disabled,
		f.owner_id IS ?1 OR EXISTS (SELECT 1 FROM file_user_state s WHERE s.file_id = f.id AND s.user_id = ?1)
		OR EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id AND (p.expiration_time IS NULL OR p.expiration_time > ?3)
			AND (p.user_id = ?1 OR p.group_id IN (SELECT value FROM json_each(?2))))
		FROM files f WHERE f.id = ?4`, known.person.UserID, groups, Now(), id).Scan(&parent, &drive, &limited, &came)
	if err != nil {
		// Deleted for good, it is asked of as one gone (wasVisible).
		return false, ignoring(err, sql.ErrNoRows)
	}
	if !came && drive != "" {
		came, err = known.inDrive(ctx, drive)
	}
	if err == nil && !came && !limited && parent != "" {
		came, err = known.sees(ctx, parent)
	}
	if err != nil {
		return false, err
	}
	known.came[id] = came
	return came, nil
}

// inDrive says whether what is in a shared drive is a person's to hear of
// whatever its items' permissions say: they are a member of it, or it is an
// app's place, which says itself who sees what is in it (place.go).
func (known *roles) inDrive(ctx context.Context, drive string) (bool, error) {
	if in, asked := known.drives[drive]; asked {
		return in, nil
	}
	app, err := known.api.appOf(ctx, known.q, drive)
	in := app != ""
	if err == nil && !in {
		var role string
		role, err = known.api.memberRole(ctx, known.q, known.person, drive)
		in = role != ""
	}
	if err != nil {
		return false, err
	}
	known.drives[drive] = in
	return in, nil
}

// sees says whether a person may read the item with an ID and is told of it.
func (known *roles) sees(ctx context.Context, id string) (bool, error) {
	held, err := known.on(ctx, id)
	if err != nil || held.role == "" {
		return false, err
	}
	return known.cameTo(ctx, id)
}

// tellsPlace says whether a person is told which folder an item is in, by an
// answer about the item: one they see and are told of (sees). A folder open by
// its link lets whoever has its ID in to all there is in it, and nobody gave
// that to who was given one item in it alone. Of an item of their own they are
// told whichever folder they see it in.
func (known *roles) tellsPlace(ctx context.Context, item *file) (bool, error) {
	if !item.Parent.Valid {
		return false, nil
	}
	if own := known.person.UserID; own != "" && item.Owner.String == own {
		held, err := known.on(ctx, item.Parent.String)
		return held.role != "", err
	}
	return known.sees(ctx, item.Parent.String)
}

// besideIt is the folder an item is in, for what a person makes of it to go in
// beside it: one they may add to and are told of (tellsPlace), else nil. What
// went in any other they would not find.
func (api *API) besideIt(ctx context.Context, q querier, person member, item *file) (*file, error) {
	told, err := api.rolesOf(q, person).tellsPlace(ctx, item)
	if err != nil || !told {
		return nil, err
	}
	folder, _, err := api.find(ctx, q, person, item.Parent.String, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || err == nil && !folder.isFolder() {
		return nil, nil
	}
	return folder, err
}

// asksOf keeps that a request named folders by their IDs, "" being none: its
// own answer names them, where the person sees them, and those in them.
func (known *roles) asksOf(ids ...string) *roles {
	for _, id := range ids {
		if id != "" {
			known.came[id] = true
		}
	}
	return known
}

// keptUp are the items of others a person keeps something of, and every
// folder above these that lets in to them. It takes the person's ID.
const keptUp = `WITH RECURSIVE kept(id) AS (
	SELECT s.file_id FROM file_user_state s INDEXED BY file_user_state_others WHERE s.user_id = ?1 AND s.others = 1
	UNION SELECT f.parent_id FROM kept JOIN files f ON f.id = kept.id WHERE f.parent_id IS NOT NULL AND f.inherited_permissions_disabled = 0)`

// keptIn are the items of others a person keeps something of that a folder
// lets in to, in the order of their IDs.
func (known *roles) keptIn(ctx context.Context, folder string) ([]string, error) {
	if known.keeps == nil {
		rows, err := known.q.QueryContext(ctx, `WITH RECURSIVE up(item, id) AS (
			SELECT s.file_id, s.file_id FROM file_user_state s INDEXED BY file_user_state_others WHERE s.user_id = ?1 AND s.others = 1
			UNION SELECT up.item, f.parent_id FROM up JOIN files f ON f.id = up.id WHERE f.parent_id IS NOT NULL AND f.inherited_permissions_disabled = 0)
			SELECT id, item FROM up WHERE id <> item ORDER BY item`, known.person.UserID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		keeps := map[string][]string{}
		for rows.Next() {
			var above, item string
			if err := rows.Scan(&above, &item); err != nil {
				return nil, err
			}
			keeps[above] = append(keeps[above], item)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		known.keeps = keeps
	}
	return known.keeps[folder], nil
}

// toldInside are the items a change of a folder is told as to a person who is
// told nothing of the folder itself (tellsPlace), and keeps something of what
// is in it: those items. What they may do with one goes by their role on the
// folder, a change of which names the folder alone, and one opened by a link
// inside a folder whose link let them in to it goes from them with that.
func (known *roles) toldInside(ctx context.Context, folder, left, taken string) ([]string, error) {
	items, err := known.keptIn(ctx, folder)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	if came, err := known.cameTo(ctx, folder); err != nil || came || known.api.sawBefore(ctx, known, folder, left, taken) {
		return nil, err
	}
	held, err := known.on(ctx, folder)
	if err != nil || held.role == "" && !known.linkLetIn(ctx, left, taken) {
		return nil, err
	}
	return items, nil
}

// What the change log says a link taken off an item reached: whoever has it,
// or a domain, whose name follows — the organization or a target audience.
const (
	takenFromAnyone = "anyone:link"
	takenFromDomain = "domain:"
)

// linkLetIn says whether a link that no longer lets a person in to an item
// did: the one taken off it reached them, or the folder it left is one they
// may read, by its link as they never came to it (sawIn). Of any other item
// they hear nothing, whatever of theirs is in it: they never knew of it.
func (known *roles) linkLetIn(ctx context.Context, left, taken string) bool {
	if left != "" {
		if held, err := known.on(ctx, left); err == nil && held.role != "" {
			return true
		}
	}
	domain, isDomain := strings.CutPrefix(taken, takenFromDomain)
	if !isDomain || domain == "" {
		// A target audience's that they are in no more has no name (changesFrom).
		return isDomain || taken == takenFromAnyone
	}
	var domains []string
	listed, err := known.api.domainsOf(ctx, known.person)
	return err == nil && json.Unmarshal([]byte(listed), &domains) == nil && slices.Contains(domains, domain)
}

// isLimited says whether an item's access is limited, or was as it was deleted
// for good: the folder it is in lets nobody in to it.
func (api *API) isLimited(ctx context.Context, id string) bool {
	var limited bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?1 AND inherited_permissions_disabled = 1)
		OR EXISTS (SELECT 1 FROM purged_files WHERE id = ?1 AND inherited_permissions_disabled = 1)`, id).Scan(&limited)
	return err != nil || limited
}
