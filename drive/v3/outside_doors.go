package v3

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// Who elsewhere reads an item is answered here alone. Each kind of record that
// has someone elsewhere read one is a door, and is a line of outsideDoors;
// whatever asks before an agent writes — a request to the API, a save in an
// editor, a file made beside another, rows put in a sheet — asks readAt, so a
// door made later is counted everywhere once it is a line there.

// outsideDoor is one such kind: the table it is kept in, and where an item is
// read by it, none for nowhere. named asks of its name and place, not of what is
// in it.
type outsideDoor struct {
	record string
	opens  func(ctx context.Context, api *API, q querier, item *file, named bool) ([]account.OutsidePlace, error)
}

var outsideDoors = []outsideDoor{
	// Whom it is shared with, or a folder it is in: people from outside, those
	// invited there who haven't come, a group with one of them in it, and anyone
	// with its link.
	{"permissions", func(ctx context.Context, api *API, q querier, item *file, _ bool) ([]account.OutsidePlace, error) {
		out, err := api.sharedOutside(ctx, q, item)
		if err == nil && !out {
			out, err = api.groupsOutside(ctx, q, item)
		}
		return keptAt(item, out), err
	}},
	// Its page on the web (publish.go), which shows it as it is now or as a
	// version was, headed by its name either way.
	{"published_files", func(ctx context.Context, _ *API, q querier, item *file, named bool) ([]account.OutsidePlace, error) {
		p, err := publicationOf(ctx, q, item.ID)
		return keptAt(item, err == nil && p != nil && p.live && p.outside && (named || p.revision == "")), err
	}},
	// A link other Leafens take things by that gives it, or a folder it is in,
	// as it is now, to whoever has the link.
	{"leafen_take_links", func(ctx context.Context, api *API, q querier, item *file, _ bool) ([]account.OutsidePlace, error) {
		if api.checks.GivenNow == nil {
			return nil, nil
		}
		within, err := idsOf(ctx, q, `WITH RECURSIVE up(id, parent) AS (SELECT id, parent_id FROM files WHERE id = ?
			UNION SELECT f.id, f.parent_id FROM files AS f JOIN up ON f.id = up.parent) SELECT id FROM up`, item.ID)
		if err != nil {
			return nil, err
		}
		return api.checks.GivenNow(ctx, bringin.KindFiles, within)
	}},
}

// groupsOutside says whether someone from outside is in a group an item is
// shared with, as each reads what the group does. Its mark says the item is
// shared with the group, and nothing of who is in it.
func (api *API) groupsOutside(ctx context.Context, q querier, item *file) (bool, error) {
	perms, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return false, err
	}
	asked := []string{""}
	for _, perm := range perms {
		if slices.Contains(asked, perm.groupID) {
			continue
		}
		asked = append(asked, perm.groupID)
		people, err := api.reachedBy(ctx, q, recipient{group: perm.groupID})
		if err != nil {
			return false, err
		}
		guests, err := api.directory.GuestsAmong(ctx, people)
		if err != nil || len(guests) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

func keptAt(item *file, out bool) []account.OutsidePlace {
	if !out {
		return nil
	}
	return []account.OutsidePlace{{ID: item.ID, Name: item.Name, Kept: true}}
}

// readAt are the places outside an item is read, each once.
func (api *API) readAt(ctx context.Context, q querier, item *file, named bool) ([]account.OutsidePlace, error) {
	places := []account.OutsidePlace{}
	for _, door := range outsideDoors {
		more, err := door.opens(ctx, api, q, item, named)
		if err != nil {
			return nil, err
		}
		for _, place := range more {
			if !slices.ContainsFunc(places, func(had account.OutsidePlace) bool { return had.ID == place.ID }) {
				places = append(places, place)
			}
		}
	}
	return places, nil
}

// readOutside says whether people outside read what is in an item.
func (api *API) readOutside(ctx context.Context, q querier, item *file) (bool, error) {
	places, err := api.readAt(ctx, q, item, false)
	return len(places) > 0, err
}
