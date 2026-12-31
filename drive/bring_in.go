package drive

import (
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	v3 "leafen.org/leafen/leafen-drive/drive/v3"
)

// BringIn is what of the drive goes to other Leafens by a link, and how what
// comes from one is brought in (internal/bringin, v3's bring_in.go): each
// asked of v3 while the drive is on, and counted for the server's stop.
func (service *Service) BringIn() bringin.Service {
	return bringin.Service{
		Kinds: v3.BringKinds,
		Offer: func(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool) (bringin.Offer, error) {
			return bringing(ctx, service, func() (bringin.Offer, error) { return service.api.BringOffer(ctx, by, thing, shapeOnly, public) })
		},
		Stands: func(ctx context.Context, by account.Identity, thing bringin.Thing) (bringin.Standing, error) {
			return bringing(ctx, service, func() (bringin.Standing, error) { return service.api.BringStands(ctx, by, thing) })
		},
		Pack: func(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
			return bringing(ctx, service, func() (bringin.Packed, error) { return service.api.BringPack(ctx, packing) })
		},
		Places: func(ctx context.Context, by account.Identity, kind, words string) ([]bringin.Place, error) {
			return bringing(ctx, service, func() ([]bringin.Place, error) { return service.api.BringPlaces(ctx, by, kind, words) })
		},
		// A part is looked through with no drive open: `leafen share check` opens
		// no data folder, and nothing of the drive's is asked.
		Look: func(ctx context.Context, looking bringin.Looking) (bringin.Contents, error) {
			return service.api.BringLook(ctx, looking)
		},
		Bring: func(ctx context.Context, part bringin.Bringing) (bringin.Turn, error) {
			return bringing(ctx, service, func() (bringin.Turn, error) { return service.api.BringPart(ctx, part) })
		},
		Held:  v3.BringHeld,
		Open:  v3.BringOpen,
		Close: v3.BringOpen,
		Undo: func(ctx context.Context, by, id string, brought bringin.Brought, state json.RawMessage) (bringin.Turn, error) {
			return bringing(ctx, service, func() (bringin.Turn, error) { return service.api.BringUndo(ctx, by, id, brought, state) })
		},
		Came: func(ctx context.Context, by account.Identity, parts []bringin.PartIn, asked bringin.Asked) ([]bringin.Came, error) {
			came, err := bringing(ctx, service, func() ([]bringin.Came, error) { return service.api.BringCame(ctx, by, parts, asked) })
			if errors.Is(err, v3.ErrBringOff) {
				// Nothing of it is read while it is off.
				return nil, nil
			}
			return came, err
		},
	}
}

func bringing[T any](ctx context.Context, service *Service, does func() (T, error)) (T, error) {
	if !service.AppFilesOn(ctx) {
		var none T
		return none, v3.ErrBringOff
	}
	service.inFlight.Add(1)
	defer service.inFlight.Add(-1)
	return does()
}
