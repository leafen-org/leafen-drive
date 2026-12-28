package v3

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
)

// Whom a file is given to, and what is given to someone, for what the
// administrators keep and find: a hold keeps what is shared with the people it
// names, and a matter's search of people finds it, the same files both. What
// is shared with someone by name, on a file itself or on a folder however far
// above it, is theirs down to where a folder or a file takes no more of what
// is above it (inherited_permissions_disabled); that goes for what is there,
// what is in the trash and what is deleted for good while the drive keeps it.
// A search finds what a group they are in is given too, which a hold on them
// leaves to the holds of whose files those are.

// ofPeople are the files some people own in their own drives and those given to
// them, by name or in a group, on the file or on a folder above it: it takes
// the people six times and the groups they are in twice. From what is given it
// goes down the folders by the index of what is in them; what is deleted has
// none, so that goes up from each file to the folder there still is, or to the
// one given.
const ofPeople = `WITH RECURSIVE given(id) AS (
		SELECT p.file_id FROM json_each(?) w CROSS JOIN permissions p INDEXED BY permissions_user ON p.user_id = w.value WHERE p.file_id IS NOT NULL
		UNION SELECT p.file_id FROM json_each(?) w CROSS JOIN purged_permissions p INDEXED BY purged_permissions_user ON p.user_id = w.value WHERE p.file_id IS NOT NULL
		UNION SELECT v.file_id FROM json_each(?) w CROSS JOIN place_viewers v INDEXED BY place_viewers_user ON v.user_id = w.value
		UNION SELECT r.file_id FROM purged_rows r WHERE r.source = 'place_viewers' AND r.kept ->> '$.user_id' IN (SELECT value FROM json_each(?))
		UNION SELECT p.file_id FROM json_each(?) g CROSS JOIN permissions p INDEXED BY permissions_group ON p.group_id = g.value WHERE p.file_id IS NOT NULL
		UNION SELECT p.file_id FROM purged_permissions p WHERE p.group_id IN (SELECT value FROM json_each(?)) AND p.file_id IS NOT NULL
	), under(id) AS (
		SELECT id FROM given
		UNION SELECT f.id FROM under u CROSS JOIN files f INDEXED BY files_parent ON f.parent_id = u.id WHERE f.inherited_permissions_disabled = 0
	), gone(id, above) AS (
		SELECT f.id, f.parent_id FROM purged_files f WHERE f.inherited_permissions_disabled = 0 AND f.parent_id IS NOT NULL
		UNION SELECT g.id, f.parent_id FROM gone g CROSS JOIN purged_files f INDEXED BY purged_files_id ON f.id = g.above WHERE f.inherited_permissions_disabled = 0 AND f.parent_id IS NOT NULL
	)
	SELECT id FROM under UNION SELECT g.id FROM gone g WHERE g.above IN (SELECT id FROM under)
	UNION SELECT f.id FROM json_each(?) w CROSS JOIN files f INDEXED BY files_owner ON f.owner_id = w.value WHERE f.drive_id IS NULL
	UNION SELECT f.id FROM json_each(?) w CROSS JOIN purged_files f INDEXED BY purged_files_owner ON f.owner_id = w.value WHERE f.drive_id IS NULL`

// ofPeopleArgs are what ofPeople takes for some people.
func (api *API) ofPeopleArgs(ctx context.Context, people []string) ([]any, error) {
	used, err := idsOf(ctx, api.store.DB(), `SELECT group_id FROM permissions WHERE file_id IS NOT NULL AND group_id IS NOT NULL
		UNION SELECT group_id FROM purged_permissions WHERE file_id IS NOT NULL AND group_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	theirs := []string{}
	for _, group := range used {
		in, err := api.everyoneIn(ctx, group)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(in, func(person string) bool { return slices.Contains(people, person) }) {
			theirs = append(theirs, group)
		}
	}
	whose, groups := listed(people), listed(theirs)
	return []any{whose, whose, whose, whose, groups, groups, whose, whose}, nil
}

// everyoneIn are the people in one of the company's groups, those whose
// accounts are turned off too: what someone who has left was given is kept and
// found as it was while they were here.
func (api *API) everyoneIn(ctx context.Context, group string) ([]string, error) {
	people, wanted := []string{}, account.AccountsWanted{Groups: []string{group}, Most: account.MostAccounts}
	for api.checks.Accounts != nil {
		page, err := api.checks.Accounts(ctx, wanted)
		if err != nil {
			return nil, err
		}
		for _, each := range page {
			people = append(people, each.UserID)
		}
		if len(page) < wanted.Most {
			break
		}
		wanted.After = page[len(page)-1].After()
	}
	return people, nil
}

// sharedWith are the people a file is shared with by name, on itself and on
// the folders above it, with the members of its shared drive, and whom an app
// lets see its own file: not whom a group or the organization lets in to a
// person's file.
func (deciding *keeper) sharedWith(ctx context.Context, item keptFile) ([]string, error) {
	people, err := idsOf(ctx, deciding.q, `WITH RECURSIVE up(id, parent, shut, depth) AS (
		SELECT id, parent_id, inherited_permissions_disabled, 0 FROM files WHERE id = ?1
		UNION ALL SELECT id, parent_id, inherited_permissions_disabled, 0 FROM purged_files WHERE id = ?1
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, up.depth + 1 FROM up JOIN files f ON f.id = up.parent WHERE up.shut = 0 AND up.depth < 100
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, up.depth + 1 FROM up JOIN purged_files f ON f.id = up.parent WHERE up.shut = 0 AND up.depth < 100)
		SELECT p.user_id FROM up CROSS JOIN permissions p ON p.file_id = up.id WHERE p.user_id IS NOT NULL
		UNION SELECT p.user_id FROM up CROSS JOIN purged_permissions p ON p.file_id = up.id WHERE p.user_id IS NOT NULL
		UNION SELECT v.user_id FROM up CROSS JOIN place_viewers v ON v.file_id = up.id WHERE v.user_id <> ''
		UNION SELECT r.kept ->> '$.user_id' FROM up CROSS JOIN purged_rows r ON r.file_id = up.id WHERE r.source = 'place_viewers' AND r.kept ->> '$.user_id' <> ''`, item.id)
	if err != nil || item.drive == "" {
		return people, err
	}
	members, read := deciding.members[item.drive]
	if !read {
		if members, err = deciding.membersOf(ctx, item.drive); err != nil {
			return nil, err
		}
		deciding.members[item.drive] = members
	}
	return append(people, members...), nil
}

// membersOf are the people of a shared drive: those it is given to, and those
// in the groups it is.
func (deciding *keeper) membersOf(ctx context.Context, drive string) ([]string, error) {
	members, err := idsOf(ctx, deciding.q, `SELECT user_id FROM permissions WHERE drive_id = ? AND user_id IS NOT NULL`, drive)
	if err != nil {
		return nil, err
	}
	groups, err := idsOf(ctx, deciding.q, `SELECT group_id FROM permissions WHERE drive_id = ? AND group_id IS NOT NULL`, drive)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		in, read := deciding.groups[group]
		if !read {
			if in, err = deciding.api.everyoneIn(ctx, group); err != nil {
				return nil, err
			}
			deciding.groups[group] = in
		}
		members = append(members, in...)
	}
	return members, nil
}
