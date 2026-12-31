package v3

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// bringUndone is how far putting a part away is.
type bringUndone struct {
	Next int `json:"next"`
	// Stays are the items that aren't the person's to put away any more.
	Stays []string `json:"stays,omitempty"`
}

// BringUndo puts all a part brought in in the trash, a turn at a time,
// wherever it was moved since. The first takes what is in it along, and what
// others put in it goes back to them (trash).
func (api *API) BringUndo(ctx context.Context, by, id string, brought bringin.Brought, state json.RawMessage) (bringin.Turn, error) {
	person, err := api.bringerAlone(ctx, account.Identity{UserID: by})
	if err != nil {
		return bringin.Turn{}, err
	}
	var ref broughtRef
	var done bringUndone
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return bringin.Turn{}, err
	}
	if len(state) > 0 {
		if err := json.Unmarshal(state, &done); err != nil {
			return bringin.Turn{}, err
		}
	}
	for until := time.Now().Add(bringTurnTime); done.Next < ref.Items && time.Now().Before(until); done.Next++ {
		name, stays, err := api.putAway(ctx, person, broughtID(id, brought.N, done.Next+1))
		if err != nil {
			return bringin.Turn{}, err
		}
		if stays {
			done.Stays = append(done.Stays, name)
		}
	}
	if done.Next < ref.Items {
		written, err := json.Marshal(done)
		return bringin.Turn{State: written, Done: done.Next, Total: ref.Items}, err
	}
	brought.LeftOut = nil
	for _, name := range done.Stays {
		brought.LeftOut = append(brought.LeftOut, bringin.LeftOut{What: "file", Name: name, Why: meant.DriveBringStays})
	}
	return bringin.Turn{End: &brought}, nil
}

// putAway puts one item in the trash, if it is out of it; stays says it isn't
// the person's to put there, and what it is called.
func (api *API) putAway(ctx context.Context, person member, id string) (name string, stays bool, err error) {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	item, role, err := api.find(ctx, tx, person, id, "reader")
	switch {
	case errors.Is(err, errNotFound), errors.Is(err, errAppManages):
		return "", false, nil
	case err != nil:
		return "", false, err
	case item.Trashed:
		return "", false, nil
	}
	if err := api.trash(ctx, tx, person, item, role); errors.As(err, new(*apiError)) {
		return item.Name, true, nil
	} else if err != nil {
		return "", false, err
	}
	return "", false, tx.Commit()
}
