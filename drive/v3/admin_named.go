package v3

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Whom an administrator names in the console: anyone the server has an account
// of, and anyone the drive still keeps something of. Naming them gives them
// nothing, so it asks neither that they may sign in — a matter is most often
// of someone who has left, whose account is off — nor that the server has
// proven their address, which one that sends no mail never does. Sharing with
// someone asks both (accountOf).

// namedByAdmin is the person an administrator names by their ID or an address
// of theirs, "" for no one.
func (api *API) namedByAdmin(ctx context.Context, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", nil
	}
	if !strings.Contains(key, "@") {
		here, err := idsOf(ctx, api.store.DB(), `SELECT user_id FROM members WHERE user_id = ?`, key)
		if err != nil || len(here) > 0 || api.checks.Accounts == nil {
			return first(here), err
		}
		found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{key}, Most: 1})
		if err != nil || len(found) == 0 {
			return "", err
		}
		return found[0].UserID, nil
	}
	if id, err := api.userKey(ctx, key); err != nil || id != "" {
		return id, err
	}
	is := func(address string) bool { return strings.EqualFold(address, key) }
	wanted := account.AccountsWanted{Find: key, Most: account.MostAccounts}
	for api.checks.Accounts != nil {
		found, err := api.checks.Accounts(ctx, wanted)
		if err != nil {
			return "", err
		}
		for _, each := range found {
			if is(each.Email) || slices.ContainsFunc(each.Addresses, is) {
				return each.UserID, nil
			}
		}
		if len(found) < wanted.Most {
			break
		}
		wanted.After = found[len(found)-1].After()
	}
	// One whose account the server has deleted, by what the drive kept of them.
	left, err := idsOf(ctx, api.store.DB(), `SELECT user_id FROM members WHERE email_address = ? COLLATE NOCASE ORDER BY left_time IS NOT NULL, left_time DESC LIMIT 1`, key)
	return first(left), err
}

// calledByAdmin are those an administrator names as the console shows people:
// as namedByAdmin takes one, or by the whole of their name, which is all it
// shows of someone with no address and several people may have.
func (api *API) calledByAdmin(ctx context.Context, key string) ([]string, error) {
	id, err := api.namedByAdmin(ctx, key)
	if err != nil || id != "" {
		return []string{id}, err
	}
	people, err := idsOf(ctx, api.store.DB(), `SELECT user_id FROM members WHERE display_name = ? COLLATE NOCASE`, strings.TrimSpace(key))
	if err == nil && len(people) == 0 {
		return nil, noPerson(key)
	}
	return people, err
}

// noPerson refuses what an administrator asks of people none of whom are
// there, and says who isn't.
func noPerson(keys ...string) error {
	return about(&apiError{status: http.StatusBadRequest, reason: "noSuchPerson", message: "There is no person " + strings.Join(keys, ", ") + " in the drive."}, keys...)
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}
