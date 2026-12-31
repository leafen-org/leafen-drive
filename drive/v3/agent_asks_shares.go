package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// Whom files that came from another drive are opened to, once they are shared
// here as they were there: those an import or a move says the people there are
// here. Its request may name none of them — a move keeps them from before — so
// the question tells each one from outside the organization, and none is left
// out of it: where there are more than a person can read through no one is
// asked, and the request goes back.

const (
	// askedOutsideMost is how many people from outside one question tells, and
	// askedOursMost how many of the organization's own by their addresses.
	askedOutsideMost = 100
	askedOursMost    = 20
)

// outsideNamed is whom an address or an ID names here as a question calls
// them, and whether they are from outside the organization: a guest, or an
// address that is no account's.
func (api *API) outsideNamed(ctx context.Context, person member, here string) (string, bool, error) {
	id, known, err := api.personFor(ctx, person, here)
	if err != nil {
		return "", false, err
	}
	if strings.Contains(here, "@") {
		if id == "" {
			return here, true, nil
		}
		outside, err := api.isOutside(ctx, id)
		return here, outside, err
	}
	if !known {
		// One of the company's groups, or no one's any more.
		return api.groupNamed(ctx, here), false, nil
	}
	outside, err := api.isOutside(ctx, id)
	if address := api.addressOf(ctx, id); address != "" {
		here = address
	}
	return here, outside, err
}

// opensAgain words the question for sharing again what came from elsewhere.
func (asking *asking) opensAgain(ctx context.Context, people map[string]string, settings migrationSettings, wanted importSharesWantedWire) error {
	outside, ours := []meant.Line{}, []meant.Line{}
	says := func(word string, given ...any) meant.Line {
		return meant.Plain(fmt.Sprintf(organizationWords[asking.language][word], given...))
	}
	for _, at := range slices.Sorted(maps.Keys(people)) {
		here, out, err := asking.api.outsideNamed(ctx, asking.person, strings.TrimSpace(people[at]))
		if err != nil {
			return err
		}
		if out {
			outside = append(outside, says("shares.outside", at, here))
		} else {
			ours = append(ours, says("shares.ours", at, here))
		}
	}
	if len(outside) > askedOutsideMost {
		return unjudged(forbidden("tooManyToAsk", fmt.Sprintf("This opens files to %d people outside the organization, more than the person can be asked about at once. Share with fewer at a time, or have them do it in Leafen.", len(outside))))
	}
	if len(ours) > askedOursMost {
		ours = []meant.Line{says("shares.many", len(ours))}
	}
	asking.details = append(append(asking.details, outside...), ours...)
	switch settings.Unmapped {
	case "keep":
		asking.more(says("shares.sameAddress"))
	case "domain":
		asking.more(says("shares.sameName", settings.Domain))
	}
	if wanted.Links {
		asking.more(says("shares.links"))
	}
	if wanted.Organization {
		asking.more(says("shares.organization"))
	}
	return nil
}

// movedTo says whom from outside a move's request has the people at the source
// be here: what comes is opened to them once it is shared as it was there.
func (api *API) movedTo(request *http.Request) ([]account.OutsidePlace, error) {
	identity, ok := account.FromRequest(request)
	if !ok || request.Body == nil {
		return nil, nil
	}
	given := migrationInput{}
	if err := json.NewDecoder(request.Body).Decode(&given); err != nil || len(given.People) == 0 {
		// What doesn't read is the handler's to refuse.
		return nil, nil
	}
	ctx := request.Context()
	person, err := api.join(ctx, identity)
	if err != nil {
		return nil, err
	}
	places := []account.OutsidePlace{}
	for _, at := range slices.Sorted(maps.Keys(given.People)) {
		here := strings.TrimSpace(given.People[at])
		if here == "" {
			continue
		}
		named, outside, err := api.outsideNamed(ctx, person, here)
		if err != nil {
			return nil, err
		}
		if one := (account.OutsidePlace{ID: strings.ToLower(named), Name: named, Opened: true}); outside && !slices.Contains(places, one) {
			places = append(places, one)
		}
	}
	return places, nil
}
