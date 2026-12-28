package v3

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// Who is outside the organization: the server's accounts are the
// organization's people, but for the guests — whom the server, or an
// administrator of the family's, says are from outside (directory.IsGuest) —, and someone at an address that has no account here is
// outside until they come as one. The organization's sharing settings
// (policy.go), the warning before a share and the mark on what is shared
// outside all go by it.

// isOutside says whether an account is a guest. Whoever asks with no sign-in
// is outside too (anonymous.go); no one at all, as a shared drive's item has
// for its owner, isn't.
func (api *API) isOutside(ctx context.Context, userID string) (bool, error) {
	switch userID {
	case "":
		return false, nil
	case AnonymousID:
		return true, nil
	}
	return api.directory.IsGuest(ctx, userID)
}

// OpenToOrganization counts the items everyone of the organization may open,
// with a link or found, and no one outside it: the files, folders and shared
// drives shared with the organization itself, what is in a folder or a drive
// not counted beside it.
func (api *API) OpenToOrganization(ctx context.Context) (int, error) {
	count := 0
	err := api.store.DB().QueryRowContext(ctx, `SELECT COUNT(DISTINCT COALESCE(p.file_id, p.drive_id)) FROM permissions p
		LEFT JOIN files f ON f.id = p.file_id LEFT JOIN drives d ON d.id = p.drive_id
		WHERE p.type = 'domain' AND p.domain IN (SELECT organization_id FROM members) AND COALESCE(f.trashed, 0) = 0 AND d.deleted_time IS NULL
			AND (p.expiration_time IS NULL OR p.expiration_time > ?)
			AND NOT EXISTS (SELECT 1 FROM permissions a WHERE a.type = 'anyone' AND (a.file_id = p.file_id OR a.drive_id = p.drive_id))`, Now()).Scan(&count)
	return count, err
}

// shutFrom says whether a person reaches nothing of someone's, whatever was
// shared: one of them blocked the other, the trust rules keep one's files from
// the other while they are on, or one is outside the organization
// and its sharing settings no longer let what goes out reach them — and with it
// what was shared with them before — or, of someone outside, what comes in
// (letsAcross). The settings are those that hold for whichever of them is in
// it, their groups' before their unit's.
func (api *API) shutFrom(ctx context.Context, q querier, person member, owner string) (bool, error) {
	if owner == "" || owner == person.UserID || person.domainAdmin {
		return false, nil
	}
	if person.anonymous() {
		published, err := person.publishedOnce(owner, func() (bool, error) { return api.publishedBy(ctx, owner) })
		return !published, err
	}
	if blocked, err := api.blockedBetween(ctx, q, person, owner); err != nil || blocked {
		return blocked, err
	}
	// The trust rules say, while they are on.
	if shut, on, err := api.distrusted(ctx, func() (trusted, error) { return api.side(ctx, owner, "") }, person.UserID); err != nil || on {
		return shut, err
	}
	out, err := api.isOutside(ctx, person.UserID)
	if err != nil {
		return false, err
	}
	theirs, err := api.isOutside(ctx, owner)
	if err != nil || out == theirs {
		return false, err
	}
	inside, other := owner, person.UserID
	if theirs {
		inside, other = other, inside
	}
	values, err := api.directory.SettingFor(ctx, inside, externalSharing)
	if err != nil {
		return false, err
	}
	lets, err := api.letsAcross(ctx, values, other, "", theirs)
	return !lets, err
}

// letsAcross says whether sharing settings let files past the edge of the
// organization, to someone outside it: an account, or only an address with
// none. comes asks the other way round, of what is theirs reaching someone the
// settings hold for. It is asked as a share is made (sharingAllows) and again
// each time what was shared is opened, listed or found (shutFrom, inDrive): a
// domain taken off the allowlist loses what its people had, and has it again
// once it is back on.
func (api *API) letsAcross(ctx context.Context, values directory.Values, userID, address string, comes bool) (bool, error) {
	switch values.Word("externalSharingMode") {
	case "DISALLOWED":
		return comes && values.Flag("allowReceivingExternalFiles"), nil
	case "ALLOWLISTED_DOMAINS":
		if comes && values.Flag("allowReceivingFilesOutsideAllowlistedDomains") {
			return true, nil
		}
		return api.allowlisted(ctx, userID, address)
	}
	return true, nil
}

// addressesHeld are the addresses of accounts from outside, kept a while as
// each item of a list asks for its person's.
type addressesHeld struct {
	sync.Mutex
	of map[string]addressesOnce
}

type addressesOnce struct {
	addresses []string
	until     time.Time
}

// allowlisted says whether the organization allowlists the domain of someone
// outside it: of one of an account's addresses that say where it is from
// (addressesOf), or, of someone with no account, of the address.
func (api *API) allowlisted(ctx context.Context, userID, address string) (bool, error) {
	if userID == "" {
		return api.directory.Allowlists(ctx, address)
	}
	addresses, err := api.addressesOf(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, each := range addresses {
		if listed, err := api.directory.Allowlists(ctx, each); err != nil || listed {
			return listed, err
		}
	}
	return false, nil
}

// addressesOf are the addresses of an account whose domain says where it is
// from (account.Account.Vouched), its own first: proven, or another's word —
// on a server that sends no mail, which proves none, that of the invitation it
// came by. One it added itself opens nothing.
func (api *API) addressesOf(ctx context.Context, userID string) ([]string, error) {
	if api.checks.Accounts == nil {
		return []string{api.addressOf(ctx, userID)}, nil
	}
	api.guestAddresses.Lock()
	kept, known := api.guestAddresses.of[userID]
	api.guestAddresses.Unlock()
	if known && time.Now().Before(kept.until) {
		return kept.addresses, nil
	}
	found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	if err != nil {
		return nil, err
	}
	one := addressesOnce{until: time.Now().Add(trustKept)}
	for _, each := range found {
		one.addresses = each.Vouched
		if at := slices.Index(each.Vouched, strings.ToLower(each.Email)); at > 0 {
			one.addresses = slices.Concat(each.Vouched[at:at+1], each.Vouched[:at], each.Vouched[at+1:])
		}
	}
	api.guestAddresses.Lock()
	defer api.guestAddresses.Unlock()
	if api.guestAddresses.of == nil || len(api.guestAddresses.of) > 10_000 {
		api.guestAddresses.of = map[string]addressesOnce{}
	}
	api.guestAddresses.of[userID] = one
	return one.addresses, nil
}

// isFrom is the address whose domain says where an account is from, "" for
// none, and its own one where nobody else's word is behind that: what lets
// someone in by their domain goes by the first, and what keeps them out by
// either.
func (api *API) isFrom(ctx context.Context, userID string) (said, claimed string, err error) {
	addresses, err := api.addressesOf(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if len(addresses) > 0 {
		said = addresses[0]
	}
	if own := api.addressOf(ctx, userID); !strings.EqualFold(own, said) {
		claimed = own
	}
	return said, claimed, nil
}

// atDomain says whether an address is at a domain.
func atDomain(address, domain string) bool {
	_, its, found := strings.Cut(address, "@")
	return found && its != "" && strings.EqualFold(its, domain)
}

// apart says whether two people aren't of one organization: what blocking
// someone and reporting what they share are for. Two guests are apart too.
func (api *API) apart(ctx context.Context, one, other string) (bool, error) {
	if one == other || one == "" || other == "" {
		return false, nil
	}
	out, err := api.isOutside(ctx, one)
	if err != nil || out {
		return out, err
	}
	return api.isOutside(ctx, other)
}

// sharedOutside says whether someone outside the organization can open an
// item, or owns it: what its mark says. Whoever has a link anyone may open is
// outside too.
func (api *API) sharedOutside(ctx context.Context, q querier, item *file) (bool, error) {
	if out, err := api.isOutside(ctx, item.Owner.String); err != nil || out {
		return out, err
	}
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return false, err
	}
	for _, perm := range perms {
		if perm.kind == "anyone" {
			return true, nil
		}
		if perm.kind != "user" {
			continue
		}
		out := perm.userID == ""
		if !out {
			if out, err = api.isOutside(ctx, perm.userID); err != nil {
				return false, err
			}
		}
		if out {
			return true, nil
		}
	}
	return false, nil
}

// blocks are the people a person blocked or who blocked them, read once for
// a request.
type blocks struct {
	once   sync.Once
	people map[string]bool
	err    error
}

// blockedBetween says whether a person blocked someone, or they them:
// neither then reaches anything of the other's, nor shares with them.
func (api *API) blockedBetween(ctx context.Context, q querier, person member, other string) (bool, error) {
	if other == "" || person.domainAdmin {
		return false, nil
	}
	if person.blocks == nil {
		people, err := blockedWith(ctx, q, person.UserID)
		return people[other], err
	}
	person.blocks.once.Do(func() { person.blocks.people, person.blocks.err = blockedWith(ctx, q, person.UserID) })
	return person.blocks.people[other], person.blocks.err
}

func blockedWith(ctx context.Context, q querier, userID string) (map[string]bool, error) {
	ids, err := idsOf(ctx, q, `SELECT blocked_id FROM blocked_people WHERE user_id = ?1 UNION SELECT user_id FROM blocked_people WHERE blocked_id = ?1`, userID)
	people := map[string]bool{}
	for _, id := range ids {
		people[id] = true
	}
	return people, err
}
