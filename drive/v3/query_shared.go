package v3

import (
	"slices"
	"strings"

	"leafen.org/leafen/leafen-drive/drive/store"
)

// Whom an item was shared with, and by whom (Leafen's own terms: the Drive
// API has none for them). A share is what someone did, read from the item's
// history: they gave a person or a group access to the item itself. What
// reaches people through a folder, a shared drive's membership or a shortcut
// was not shared with them so, and a change of a role is no share. Whoever made
// it keeps it as the item goes to another owner, or as their own role on it
// falls; it is gone once whom it was with has nothing on the item itself any
// more. Each term tells the person only what they did themselves, and who
// shared with them.

// sharesTo are the items shared with someone, whom said as the history says
// it (store.SharedWith), by the index of shares.
func sharesTo(whom string) string {
	return `SELECT a.file_id FROM activities a INDEXED BY activities_shares_with WHERE ` + store.ShareGiven("a") + ` AND ` + store.SharedWith("a") + ` ` + whom
}

// standing is what lets a permission p in now: one that hasn't ended.
const standing = `(p.expiration_time IS NULL OR p.expiration_time > ?)`

// unsaidShare is, of permissions p, one whose history says nothing of who
// gave it, such as one that came with an import: an item's owner is taken to
// have given it. Left out are the access that stays with who had made the
// item as its ownership went to another, which nobody gave them, and what is
// known to be another's share. It takes the time now and the owner.
var unsaidShare = `p.role <> 'owner' AND p.type IN ('user', 'group') AND ` + standing + `
	AND NOT EXISTS (` + sharesTo(`IN ('people/' || p.user_id, 'groups/' || p.group_id, p.email_address, CASE WHEN p.group_id IS NOT NULL THEN '' END)`) + ` AND a.file_id = p.file_id)
	AND NOT EXISTS (SELECT 1 FROM activities c WHERE c.file_id = p.file_id AND c.action = 'create' AND c.actor_id = p.user_id)
	AND NOT EXISTS (SELECT 1 FROM file_user_state k WHERE k.file_id = p.file_id AND k.user_id = p.user_id AND k.sharing_user_id <> ?)`

// sharedTo selects what the person shared with someone ("'x' in sharedTo"): a
// person or an address, or a group; with themself, what was shared with them.
func (parser *queryParser) sharedTo(who whom) string {
	var terms []string
	if who.me {
		parser.facts.shared = parser.facts.shared || parser.depth == 0 && who.alone()
		terms = append(terms, parser.sharedWithMe(true))
	}
	// Someone who had no account as it was shared with them is in its history
	// by their address, which only who asks by it is answered by.
	if len(who.ids)+len(who.addresses) > 0 {
		terms = append(terms, parser.sharedBy(who.ids, who.addresses, nil))
	}
	if len(who.groups) > 0 {
		terms = append(terms, parser.sharedBy(nil, nil, who.groups))
	}
	if len(terms) == 0 {
		return "0"
	}
	return "(" + strings.Join(terms, " OR ") + ")"
}

// sharedBy selects what the person shared with these, who have it still.
func (parser *queryParser) sharedBy(ids, addresses, groups []string) string {
	me := parser.person.UserID
	said := slices.Clone(addresses)
	for _, id := range ids {
		said = append(said, "people/"+id)
	}
	for _, group := range groups {
		said = append(said, "groups/"+group)
	}
	if len(groups) > 0 {
		said = append(said, "")
	}
	// Those who own it now have it too.
	owns, owner := "0", []any(nil)
	if len(ids) > 0 {
		condition, arg := oneOf("f.owner_id", ids)
		owns, owner = condition, []any{arg}
	}
	with, args := isWith(ids, addresses, groups)
	held := `SELECT p.file_id FROM permissions p WHERE p.file_id IS NOT NULL AND ` + with + ` AND `
	parser.args = slices.Concat(parser.args, []any{listed(said), me}, owner, args, []any{Now(), me}, args, []any{Now(), me})
	return `(f.id IN (` + sharesTo("IN (SELECT value FROM json_each(?))") + ` AND a.actor_id = ?) AND (` + owns + ` OR f.id IN (` + held + standing + `))
		OR f.owner_id IS ? AND f.id IN (` + held + unsaidShare + `))`
}

// sharedByMe selects what the person shared with anyone ("sharedByMe").
func (parser *queryParser) sharedByMe(want bool) string {
	me := parser.person.UserID
	parser.args = append(parser.args, me, Now(), me, Now(), me)
	condition := `(f.id IN (SELECT a.file_id FROM activities a JOIN files o ON o.id = a.file_id
			WHERE a.actor_id = ? AND ` + store.ShareGiven("a") + ` AND (` + store.SharedWith("a") + ` = 'people/' || o.owner_id
				OR EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = a.file_id AND ` + standing + ` AND ` + store.SharedWith("a") + ` IN (
					'people/' || p.user_id, 'groups/' || p.group_id, p.email_address, CASE WHEN p.group_id IS NOT NULL THEN '' END,
					(SELECT lower(m.email_address) FROM members m WHERE m.user_id = p.user_id)))))
		OR f.owner_id IS ? AND EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id AND ` + unsaidShare + `))`
	if !want {
		return "NOT " + condition
	}
	return condition
}

// sharedFrom selects what someone shared with the person ("'x' in
// sharedFrom"), its owner or not; from themself, what they shared with others.
func (parser *queryParser) sharedFrom(who whom) string {
	var terms []string
	if who.me {
		terms = append(terms, parser.sharedByMe(true))
	}
	if len(who.ids) > 0 {
		parser.facts.shared = parser.facts.shared || parser.depth == 0 && !who.me
		condition := parser.sharedWithMe(true)
		ids := listed(who.ids)
		parser.args = append(parser.args, ids, ids, "people/"+parser.person.UserID, ids)
		const them = `IN (SELECT value FROM json_each(?))`
		terms = append(terms, `(`+condition+` AND (s.sharing_user_id `+them+` OR s.sharing_user_id IS NULL AND f.owner_id `+them+`
			OR f.id IN (`+sharesTo("= ?")+` AND a.actor_id `+them+`)))`)
	}
	if len(terms) == 0 {
		return "0"
	}
	return "(" + strings.Join(terms, " OR ") + ")"
}
