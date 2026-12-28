package v3

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Letters: mail one person writes to others about an item — to the people it
// is shared with, to a shared drive's members, or with its link to someone
// else. It goes in the sender's name to people with an account here, the
// server's mail keeping its one sender, and to their Activity, as an account
// may have no address and a server may send no mail. It lets no one in: one who
// can't open the item asks for access from its link. The Drive API has no such
// method; it is Leafen's own, beside the permissions
// (contracts/drive-letters-wire.json).

// mostLetters is how many people one letter goes to, as many as an item is
// shared with at most.
const mostLetters = 600

func (api *API) sendLetter(response http.ResponseWriter, request *http.Request, person member) {
	var wanted letterWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	sent, missed, err := api.write(ctx, tx, person, id, wanted)
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(letterSentWire{Kind: "drive#letter", Sent: sent, NotSent: missed}))
}

// write queues a letter for each person it goes to, answering how many and
// the addresses it can't go to: no account here has them.
func (api *API) write(ctx context.Context, q querier, person member, id string, wanted letterWire) (int, []string, error) {
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return 0, nil, err
	}
	people, missed := []string{}, []string{}
	for _, address := range wanted.To {
		reached, known, err := api.personFor(ctx, person, address)
		if err == nil && !known {
			reached = strings.TrimSpace(address)
			known, err = api.namesTo(ctx, q, item, role, reached)
		}
		if err != nil {
			return 0, nil, err
		}
		if known {
			blocked, err := api.blockedBetween(ctx, q, person, reached)
			if err != nil {
				return 0, nil, err
			}
			known = !blocked
		}
		if !known {
			missed = append(missed, strings.TrimSpace(address))
			continue
		}
		people = append(people, reached)
	}
	for _, key := range wanted.GroupID {
		group, err := api.groupFor(ctx, person, key)
		if err != nil {
			return 0, nil, err
		}
		members, err := api.reachedBy(ctx, q, recipient{group: group.ID})
		if err != nil {
			return 0, nil, err
		}
		people = append(people, members...)
	}
	if len(people) > mostLetters {
		return 0, nil, invalid("A letter goes to up to 600 people.")
	}
	if len(people) == 0 && len(missed) > 0 {
		return 0, nil, about(invalid("None of these addresses has an account on this server."), missed...)
	}
	subject := strings.TrimSpace(wanted.Subject)
	if subject == "" {
		subject = item.Name
	}
	letter := notice{kind: "letter", file: item.ID, actor: person.UserID, subject: subject, message: strings.TrimSpace(wanted.Message)}
	sent := map[string]bool{person.UserID: true}
	for _, userID := range people {
		if sent[userID] {
			continue
		}
		sent[userID] = true
		letter.user = userID
		if err := tell(ctx, q, letter); err != nil {
			return 0, nil, err
		}
	}
	if wanted.CopyToMe {
		// tell keeps a notice from whoever caused it; a copy is asked for.
		letter.user, letter.actor = person.UserID, ""
		if err := tell(ctx, q, letter); err != nil {
			return 0, nil, err
		}
	}
	return len(sent) - 1, missed, nil
}

// namesTo says whether the item itself names an account that may use the drive
// to someone with the role: its owner, whom it names to everyone who opens it,
// or one of the people it is shared with, to those who may see them. They are
// written to by their IDs though the directory shows the person no one, as it
// does a guest, or everyone where people here don't find each other.
func (api *API) namesTo(ctx context.Context, q querier, item *file, role, userID string) (bool, error) {
	if userID == "" || api.checks.Accounts == nil {
		return false, nil
	}
	if item.Owner.String != userID {
		if !mayReadSharing(item, role) {
			return false, nil
		}
		perms, err := api.permissionsOf(ctx, q, item)
		if err != nil || !slices.ContainsFunc(perms, func(perm permission) bool { return perm.userID == userID }) {
			return false, err
		}
	}
	people, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{userID}, Most: 1})
	return len(people) > 0 && !people[0].Suspended, err
}
