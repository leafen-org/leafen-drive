package v3

import (
	"context"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Who a query means by the value it gives in owners, writers, readers,
// sharedWith, sharedTo and sharedFrom: "me", an address, an account's ID, a
// group by "group:" and its ID, or, as people type it, a name or the start of
// an address. A name may be several people's, and each of them is meant: a
// person looking for all they opened to someone is shown too much sooner than
// told there is nothing.
//
// A name is looked for among everyone with an account here, found in the
// directory or not — a guest, someone who left —, as the items it is asked of
// say it already: who owns one, who shared it, and, where the person sees its
// sharing, whom it is shared with. It tells nothing of an item they don't see,
// and never by an address an item doesn't show — to an installed app, which is
// shown no one's (app_addresses.go), by none of the letters of one: it gives
// the whole of an address it has.
type whom struct {
	// me is whether the person themself is meant.
	me bool
	// ids are the others' accounts, addresses the ones access or a share is
	// kept by where it was given to no account, in lower case, and groups the
	// company's groups' IDs.
	ids, addresses, groups []string
}

// alone is whether it is the person themself who is meant and no one else.
func (who whom) alone() bool {
	return who.me && len(who.ids)+len(who.addresses)+len(who.groups) == 0
}

// all are the accounts meant, the person's own too.
func (who whom) all(person member) []string {
	if who.me {
		return append([]string{person.UserID}, who.ids...)
	}
	return who.ids
}

// meant reads such a value for a person.
func (api *API) meant(ctx context.Context, q querier, person member, value string) (whom, error) {
	value = strings.TrimSpace(value)
	if group, is := strings.CutPrefix(value, "group:"); is {
		return whom{groups: []string{group}}, nil
	}
	if value == "me" || value == person.UserID {
		return whom{me: true}, nil
	}
	if value == "" {
		return whom{}, nil
	}
	if strings.Contains(value, "@") {
		id, err := api.seenAs(ctx, person, value)
		found := whom{me: id == person.UserID, addresses: []string{strings.ToLower(value)}}
		if id != "" && !found.me {
			found.ids = []string{id}
		}
		return found, err
	}
	found, err := api.called(ctx, person, value)
	if err != nil {
		return whom{}, err
	}
	if person.App.ID == "" {
		if found.addresses, err = waitingAt(ctx, q, value); err != nil {
			return whom{}, err
		}
	}
	// An account's ID, one that is gone too: what it owned may be here still.
	found.ids = append(found.ids, value)
	return found, nil
}

// called are the people and the company's groups a word of whose name, or
// whose address, starts with a text, as the share dialog finds them.
func (api *API) called(ctx context.Context, person member, text string) (whom, error) {
	found, wanted := whom{}, strings.ToLower(text)
	starts := func(name string) bool { return strings.Contains(" "+strings.ToLower(name), " "+wanted) }
	for asked := (account.AccountsWanted{Find: text, Most: account.MostAccounts}); api.checks.Accounts != nil; {
		page, err := api.checks.Accounts(ctx, asked)
		if err != nil {
			return whom{}, err
		}
		for _, each := range page {
			switch {
			case !starts(each.Name) && !strings.HasPrefix(strings.ToLower(each.Email), wanted):
				// By another address of theirs, which no item says.
			case each.UserID == person.UserID:
				found.me = true
			default:
				found.ids = append(found.ids, each.UserID)
			}
		}
		if len(page) < asked.Most {
			break
		}
		asked.After = page[len(page)-1].After()
	}
	if api.checks.CompanyGroups != nil {
		groups, err := api.checks.CompanyGroups(ctx)
		if err != nil {
			return whom{}, err
		}
		for _, group := range groups {
			if starts(group.Name) {
				found.groups = append(found.groups, group.ID)
			}
		}
	}
	return found, nil
}

// waitingAt are the addresses access waits at, given to no account yet, that
// start with a text.
func waitingAt(ctx context.Context, q querier, text string) ([]string, error) {
	return idsOf(ctx, q, `SELECT DISTINCT lower(email_address) FROM permissions
		WHERE user_id IS NULL AND type = 'user' AND email_address LIKE ? ESCAPE '\'`, likeEscape(text)+"%")
}

// oneOf is the condition that a column is one of these, taking one argument.
func oneOf(column string, values []string) (string, any) {
	if len(values) == 1 {
		return column + " = ?", values[0]
	}
	return column + " IN (SELECT value FROM json_each(?))", listed(values)
}

// isWith is the condition that a permission p is one of theirs, with its
// arguments: an address counts only where no account has the permission.
func isWith(ids, addresses, groups []string) (string, []any) {
	var terms []string
	var args []any
	for _, each := range []struct {
		column string
		values []string
	}{{"p.user_id", ids}, {"p.user_id IS NULL AND lower(p.email_address)", addresses}, {"p.group_id", groups}} {
		if len(each.values) > 0 {
			term, arg := oneOf(each.column, each.values)
			terms, args = append(terms, term), append(args, arg)
		}
	}
	if len(terms) == 0 {
		return "0", nil
	}
	return "(" + strings.Join(terms, " OR ") + ")", args
}

// ownedBy selects what the people meant own.
func (parser *queryParser) ownedBy(who whom) string {
	ids := who.all(parser.person)
	if len(ids) == 0 {
		return "0"
	}
	parser.facts.mine = parser.facts.mine || parser.depth == 0 && who.alone()
	condition, arg := oneOf("f.owner_id", ids)
	parser.args = append(parser.args, arg)
	return condition
}

const (
	rolesWriting = "'owner', 'organizer', 'fileOrganizer', 'writer'"
	rolesReading = rolesWriting + ", 'commenter', 'reader'"
)

// openedBy selects what the people and groups meant open, or may edit, by
// roles: what they own too, unless given is asked, which is of what others gave
// them. What the person themself opens they know; of anyone else, only where
// they see the sharing.
func (parser *queryParser) openedBy(who whom, roles string, given bool) (string, error) {
	var terms []string
	if who.me {
		var address []string
		if parser.person.Email != "" {
			address = []string{strings.ToLower(parser.person.Email)}
		}
		terms = append(terms, parser.heldBy([]string{parser.person.UserID}, address, nil, roles, given))
	}
	if len(who.ids)+len(who.addresses)+len(who.groups) > 0 {
		others, err := parser.whereSharingShows(parser.heldBy(who.ids, who.addresses, who.groups, roles, given))
		if err != nil {
			return "", err
		}
		terms = append(terms, others)
	}
	if len(terms) == 0 {
		return "0", nil
	}
	return "(" + strings.Join(terms, " OR ") + ")", nil
}

// heldBy selects what these open by roles, all of which let one read or edit:
// what they own, unless given is asked, what permissions give them, and what
// others put in their folders, which they edit.
func (parser *queryParser) heldBy(ids, addresses, groups []string, roles string, given bool) string {
	held, args := isWith(ids, addresses, groups)
	held = "p.role IN (" + roles + ") AND " + held
	if given && len(ids) > 1 {
		return parser.givenByOthers(held, ids, args...)
	}
	if len(ids) == 0 {
		return parser.given(held, args...)
	}
	if owns, arg := oneOf("f.owner_id", ids); !given {
		parser.args = append(parser.args, arg)
		return "(" + owns + " OR " + parser.given(held, args...) + " OR " + parser.inFoldersOf(listed(ids)) + ")"
	}
	parser.args = append(parser.args, ids[0])
	return "(f.owner_id IS NOT ? AND (" + parser.given(held, args...) + " OR " + parser.inFoldersOf(listed(ids)) + "))"
}

// givenByOthers is given, with what others put in the folders of these, but for
// what the one a permission is of, or whose folder it is, owns themself: of
// several people, one's item shared with another is found, and one shared with
// nobody but its owner isn't.
func (parser *queryParser) givenByOthers(condition string, ids []string, args ...any) string {
	condition = `(` + condition + `) AND ` + standing
	args = append(args, Now())
	for range 3 {
		parser.args = append(parser.args, args...)
	}
	parser.args = append(parser.args, listed(ids))
	return `(f.id IN (SELECT p.file_id FROM permissions p JOIN files o ON o.id = p.file_id WHERE p.user_id IS NOT o.owner_id AND ` + condition + `)
		OR f.drive_id IS NOT NULL AND f.drive_id IN (SELECT p.drive_id FROM permissions p WHERE p.drive_id IS NOT NULL AND ` + condition + `)
		OR f.id IN (WITH RECURSIVE down(id, who) AS (
			SELECT p.file_id, p.user_id FROM permissions p JOIN files x ON x.id = p.file_id WHERE x.mime_type = 'application/vnd.google-apps.folder' AND ` + condition + `
			UNION SELECT x.id, x.owner_id FROM files x WHERE x.owner_id IN (SELECT value FROM json_each(?)) AND x.mime_type = 'application/vnd.google-apps.folder'
			UNION SELECT c.id, down.who FROM down JOIN files c INDEXED BY files_folders ON c.parent_id = down.id
				WHERE c.mime_type = 'application/vnd.google-apps.folder' AND c.inherited_permissions_disabled = 0)
			SELECT i.id FROM down JOIN files i ON i.parent_id = down.id WHERE i.inherited_permissions_disabled = 0 AND i.owner_id IS NOT down.who))`
}
