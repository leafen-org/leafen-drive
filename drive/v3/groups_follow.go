package v3

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-drive/drive/guarded"
)

// Telling who comes into one of the company's groups, or leaves it, of what
// was shared with it. What it opens follows who is in it by itself, as each
// call asks (groups.go); an open list, an app or a computer that keeps the
// files follows the change log, where nothing told of it. The server says
// with one word that something of its groups changed
// (directory.Version), whichever way it did — an administrator's list, a
// company directory's, a suspension, a place that ran out, the group deleted
// —; then who is in each group something is shared with is compared with who
// was, a question or two for one that is the same however many are in it, and
// each who came or left has one line in the change log, however much is
// shared with it. That line is read as each of those items, by them alone
// (changesFrom). A target audience is followed as a group is
// (audiences_follow.go).

const (
	// groupsEvery is how often the server is asked whether anything of its groups changed.
	groupsEvery = 5 * time.Second
	// groupPeopleAtOnce is how many people one write takes up.
	groupPeopleAtOnce = 500
	// changeOfMember is a change that is a person's and a group's, by the
	// kinds of the ones looked over (changeLooked).
	changeOfMember = "member"
)

// changeLooked are the columns of a change as it is looked over for whom it
// is to be told: its kind, what it is of, the folder left and whom it took
// that from (hearsOf); changeOfSomething leaves out one of nothing.
const (
	changeLooked = `CASE WHEN member_id IS NULL THEN change_type ELSE '` + changeOfMember + `' END, COALESCE(file_id, drive_id, group_id),
		COALESCE(left_parent, ''), COALESCE('user:' || member_id, taken_from, '')`
	changeOfSomething = `COALESCE(file_id, drive_id, group_id) IS NOT NULL`
)

// FollowGroups keeps up for as long as the drive's file is open; the drive
// begins it once an opening.
func (api *API) FollowGroups() {
	checks, opening := api.checks, api.teller.opening
	if checks.AccountsVersion == nil || checks.CompanyGroups == nil || checks.CompanyGroupsAmong == nil || checks.InCompanyGroups == nil || checks.Accounts == nil {
		return
	}
	// upTo is what the server and the drive said of the groups as they were last taken up.
	upTo, said := "", ""
	for api.unheld() {
		var err error
		rest := groupsEvery
		if guarded.Run("following the company's groups", func() { upTo, err = api.followGroups(opening, upTo) }) {
			rest = guarded.Rest
		}
		// A failure that lasts is said once; the next look starts over.
		now := ""
		if err != nil && opening.Err() == nil {
			now = err.Error()
		}
		if now != "" && now != said {
			log.Printf("drive: who is in the company's groups isn't taken up yet, and is tried again: %v", err)
		}
		said = now
		select {
		case <-time.After(rest):
		case <-opening.Stopping():
			return
		case <-opening.Done():
			return
		}
	}
}

// followGroups brings who is in the groups something is shared with up to
// what the server says now, tells of who came and left, and gives what the
// groups are taken up to: nothing is looked at while that is said still.
func (api *API) followGroups(ctx context.Context, upTo string) (string, error) {
	db := api.store.DB()
	named, err := groupsNamed(ctx, db)
	if err != nil {
		return upTo, err
	}
	followed, err := idsOf(ctx, db, `SELECT group_id FROM groups_followed`)
	if err != nil {
		return upTo, err
	}
	// Read before the audiences are: what changes as they are read is taken up next time.
	version, err := api.directory.Version(ctx)
	if err != nil {
		return upTo, err
	}
	audiences, err := api.audiencesNamed(ctx, db, followed)
	if err != nil || len(named)+len(audiences)+len(followed) == 0 {
		return upTo, err
	}
	// What is followed: the groups named, those in an audience named, and those audiences.
	used, shared := slices.Clone(named), []string{}
	for _, audience := range audiences {
		used, shared = append(used, audience.Groups...), append(shared, audience.Domain(""))
	}
	slices.Sort(used)
	used = slices.Compact(used)
	if version += "/" + strings.Join(slices.Concat(used, shared), " "); version == upTo {
		return upTo, nil
	}
	for _, group := range followed {
		// Nothing is shared with it any more; its people go with it.
		if !slices.Contains(used, group) && !slices.Contains(shared, group) {
			if _, err := db.ExecContext(ctx, `DELETE FROM groups_followed WHERE group_id = ?`, group); err != nil {
				return upTo, err
			}
		}
	}
	groups, err := api.checks.CompanyGroups(ctx)
	if err != nil {
		return upTo, err
	}
	totals := map[string]int{}
	for _, group := range groups {
		totals[group.ID] = group.Members
	}
	told := false
	for _, group := range used {
		if !slices.Contains(followed, group) {
			err = api.beginGroup(ctx, group)
		} else {
			var changed bool
			changed, err = api.followGroup(ctx, group, totals[group], slices.Contains(named, group))
			told = told || changed
		}
		if err != nil {
			break
		}
	}
	if err == nil {
		var changed bool
		changed, err = api.followAudiences(ctx, audiences, followed)
		told = told || changed
	}
	if told {
		api.tellSoon()
		api.tellScreensSoon()
	}
	if err != nil {
		return upTo, err
	}
	return version, nil
}

// groupsNamed are the groups a permission names, found one after another in
// its index, not among every permission.
func groupsNamed(ctx context.Context, q querier) ([]string, error) {
	return idsOf(ctx, q, `WITH RECURSIVE named(id) AS (SELECT MIN(group_id) FROM permissions WHERE group_id > ''
			UNION ALL SELECT (SELECT MIN(group_id) FROM permissions WHERE group_id > named.id) FROM named WHERE named.id IS NOT NULL)
		SELECT id FROM named WHERE id IS NOT NULL`)
}

// beginGroup takes up who is in a group something was just shared with: the
// share told them already.
func (api *API) beginGroup(ctx context.Context, group string) error {
	people, err := api.peopleOfGroup(ctx, group)
	if err != nil {
		return err
	}
	return api.beginWith(ctx, group, people)
}

// beginWith keeps who is in a group, or a target audience, from now on.
func (api *API) beginWith(ctx context.Context, group string, people []string) error {
	return inTransaction(ctx, api.store.DB(), func(tx querier) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO groups_followed (group_id) VALUES (?)`, group); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO group_people (group_id, user_id) SELECT ?, value FROM json_each(?)`, group, listed(people))
		return err
	})
}

// followGroup takes up who came into a group and who left it, and says
// whether anyone was told of it: each is where a permission names the group,
// not only an audience it is in, which tells its own. total is how many are
// in it.
func (api *API) followGroup(ctx context.Context, group string, total int, named bool) (bool, error) {
	known, err := idsOf(ctx, api.store.DB(), `SELECT user_id FROM group_people WHERE group_id = ?`, group)
	if err != nil {
		return false, err
	}
	came, left, err := api.groupMoved(ctx, group, known, total)
	if err != nil {
		return false, err
	}
	return named && len(came)+len(left) > 0, api.keepMoved(ctx, group, came, left, named)
}

// keepMoved keeps who came into a group, or a target audience, and who left
// it, with a line of the change log for each where it is to be told.
func (api *API) keepMoved(ctx context.Context, group string, came, left []string, tell bool) error {
	for _, moved := range []struct {
		people    []string
		gone      int
		statement string
	}{
		{left, 1, `DELETE FROM group_people WHERE group_id = ?1 AND user_id IN (SELECT value FROM json_each(?2))`},
		{came, 0, `INSERT INTO group_people (group_id, user_id) SELECT ?1, value FROM json_each(?2)`},
	} {
		for people := range slices.Chunk(moved.people, groupPeopleAtOnce) {
			if err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
				if _, err := tx.ExecContext(ctx, moved.statement, group, listed(people)); err != nil || !tell {
					return err
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO changes (change_type, removed, time, member_id, group_id) SELECT 'file', ?, ?, value, ? FROM json_each(?)`,
					moved.gone, Now(), group, listed(people))
				return err
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// groupMoved is who came into a group and who left it since it was last
// taken up. One the same as it was is known without being read: as many are
// in it as were, and all who were still are.
func (api *API) groupMoved(ctx context.Context, group string, known []string, total int) (came, left []string, err error) {
	if total == 0 {
		return nil, known, nil
	}
	if len(known) == total {
		still, err := api.checks.CompanyGroupsAmong(ctx, known)
		if err != nil {
			return nil, nil, err
		}
		if slices.ContainsFunc(still, func(one account.CompanyGroup) bool { return one.ID == group && one.Members == total }) {
			return nil, nil, nil
		}
	}
	people, err := api.peopleOfGroup(ctx, group)
	if err != nil {
		return nil, nil, err
	}
	was, now := map[string]bool{}, map[string]bool{}
	for _, id := range known {
		was[id] = true
	}
	for _, id := range people {
		if now[id] = true; !was[id] {
			came = append(came, id)
		}
	}
	for _, id := range known {
		if now[id] {
			continue
		}
		// One whose address changed as the pages were read is on none of
		// them: nobody has left before they are asked about alone.
		in, err := api.checks.InCompanyGroups(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(in, group) {
			left = append(left, id)
		}
	}
	return came, left, nil
}

// peopleOfGroup are the accounts in a group, each once.
func (api *API) peopleOfGroup(ctx context.Context, group string) ([]string, error) {
	var people []string
	seen, wanted := map[string]bool{}, account.AccountsWanted{Groups: []string{group}, Most: account.MostAccounts}
	for {
		page, err := api.checks.Accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, one := range page {
			if !seen[one.UserID] {
				people, seen[one.UserID] = append(people, one.UserID), true
			}
		}
		if len(page) < wanted.Most {
			return people, nil
		}
		wanted.After = page[len(page)-1].After()
	}
}

// sharedWithGroup is the SQL condition, on a permission p, for one that
// names a group, or a target audience by its domain: it takes that after a
// person's ID.
const sharedWithGroup = `(p.group_id = ?2 OR p.type = 'domain' AND p.domain = ?2)`

// groupItem is an item, or a shared drive, shared with a group or a target
// audience; linked is one open to an audience by its link, given to nobody,
// and kept whether a person keeps something of it, or of what is in it.
type groupItem struct {
	id           string
	linked, kept bool
}

// groupItemsAtOnce is how many of a group's items are read at once.
const groupItemsAtOnce = 1000

// groupItemsToldOf are the items and shared drives shared with a group that a
// person who came into it or left it may be told of: those given to it, and
// those open to it by a link that they came to, or to something in. They are
// read as groupItems reads them.
func (known *roles) groupItemsToldOf(ctx context.Context, group, until, after string, most int) ([]groupItem, error) {
	var told []groupItem
	for {
		items, err := known.api.groupItems(ctx, known.q, known.person, group, until, after, groupItemsAtOnce)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			after = item.id
			hears := !item.linked || item.kept
			if !hears {
				if hears, err = known.cameTo(ctx, item.id); err != nil {
					return nil, err
				}
			}
			if !hears {
				continue
			}
			if told = append(told, item); len(told) == most {
				return told, nil
			}
		}
		if len(items) < groupItemsAtOnce {
			return told, nil
		}
	}
}

// groupItems are the items and shared drives shared with a group, by a time
// where one is given (until), in the order of their IDs, up to most of those
// after one.
func (api *API) groupItems(ctx context.Context, q querier, person member, group, until, after string, most int) ([]groupItem, error) {
	rows, err := q.QueryContext(ctx, keptUp+` SELECT COALESCE(p.file_id, p.drive_id) AS item, MIN(p.file_id IS NOT NULL AND p.type = 'domain'),
			COALESCE(p.file_id, p.drive_id) IN (SELECT id FROM kept) FROM permissions p
		WHERE `+sharedWithGroup+` AND (?3 = '' OR p.created_time <= ?3) AND COALESCE(p.file_id, p.drive_id) > ?4 GROUP BY item ORDER BY item LIMIT ?5`,
		person.UserID, group, until, after, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []groupItem
	for rows.Next() {
		var one groupItem
		if err := rows.Scan(&one.id, &one.linked, &one.kept); err != nil {
			return nil, err
		}
		items = append(items, one)
	}
	return items, rows.Err()
}

// hearsOfGroup says whether something shared with a group is among the
// changes wanted and theirs to hear of (told_of.go), for one who came into it
// or left it.
func (api *API) hearsOfGroup(ctx context.Context, person member, wanted changesWanted, group string) (bool, error) {
	if wanted.Mine {
		return false, nil
	}
	var hears bool
	err := api.store.DB().QueryRowContext(ctx, keptUp+` SELECT EXISTS (SELECT 1 FROM permissions p JOIN files f ON f.id = COALESCE(p.file_id, p.drive_id)
		WHERE `+sharedWithGroup+` AND (p.group_id = ?2 OR p.file_id IS NULL OR p.file_id IN (SELECT id FROM kept))
		AND CASE WHEN ?3 <> '' THEN f.drive_id = ?3 ELSE ?4 OR f.drive_id IS NULL END)`,
		person.UserID, group, wanted.Drive, wanted.Shared).Scan(&hears)
	return hears, err
}

// leftGroup says whether the person was in a group and left it since a time,
// "" for ever, as the change log tells.
func (api *API) leftGroup(ctx context.Context, person member, group, since string) (bool, error) {
	var left bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM changes WHERE member_id = ? AND group_id = ? AND removed = 1 AND time >= ?)`,
		person.UserID, group, since).Scan(&left)
	return left, err
}
