package v3

import (
	"context"

	"leafen.org/leafen/internal/account"
)

// The drive has no notices that wait to be read: what is shared, said or
// done is on the Activity page when a person looks, and nothing notes that
// they did. What waits there is a request only they, or they among others,
// can answer; it is what the drive's numbers count — at its Activity place,
// on the start screen and on the desktop app's icon —, and a request leaves
// them all as it is answered, by whoever answers it, or taken back.

// requestsMost is as far as they count: beyond it the numbers say 99+.
const requestsMost = 100

// waitingOn is, in SQL, an open request the person themself has yet to
// answer: an approval stays open on the page till its other reviewers have.
const waitingOn = openRequests + ` AND (n.kind <> 'approvalRequest'
	OR n.ref_id IN (SELECT v.approval_id FROM approval_reviewers v WHERE v.reviewer_id = n.user_id AND v.response = 'NO_RESPONSE'))`

// requestsWaiting is how many requests on the person's Activity page wait
// for their answer, each once though they were told of it again.
func (api *API) requestsWaiting(ctx context.Context, person member) (int, error) {
	notices, err := api.inboxNotices(ctx, person, false, waitingOn, -1)
	if err != nil {
		return 0, err
	}
	return api.requestsIn(ctx, person, notices)
}

// waits is the same by the person's account, for the server's own screens:
// none for one who may act no more, or whose drive is off. Who the person is
// is read only where something may wait.
func (api *API) waits(ctx context.Context, userID string) (int, error) {
	notices, err := api.inboxNotices(ctx, member{Identity: account.Identity{UserID: userID}}, false, waitingOn, -1)
	if err != nil || len(notices) == 0 {
		return 0, err
	}
	person, acts, err := api.linkPerson(ctx, userID)
	if err != nil || !acts {
		return 0, err
	}
	return api.requestsIn(ctx, person, notices)
}

func (api *API) requestsIn(ctx context.Context, person member, notices []inboxNotice) (int, error) {
	type request struct{ kind, of string }
	waiting := map[request]bool{}
	for _, r := range notices {
		one := request{r.kind, r.ref.String}
		if r.kind == "templateRequest" || r.kind == "signatureRequest" {
			one.of = r.fileID
		}
		if waiting[one] {
			continue
		}
		item, role, _, err := api.inboxShows(ctx, person, r)
		if err != nil {
			return 0, err
		}
		// Told of it once, they may have lost the right to answer it since.
		answers := item != nil
		if answers && r.kind == "accessRequest" {
			answers = mayShare(item, role)
		} else if answers && r.kind == "templateRequest" {
			if answers, err = api.administers(ctx, person.UserID); err != nil {
				return 0, err
			}
		}
		if answers {
			waiting[one] = true
		}
		if len(waiting) == requestsMost {
			break
		}
	}
	return len(waiting), nil
}
