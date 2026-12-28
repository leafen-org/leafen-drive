package drive

import (
	"context"
	"errors"
)

// Uses says whether an account uses the drive and may open it
// (app.Service's Uses); whoever does opens its files in the office too.
func (service *Service) Uses(ctx context.Context, userID string) (bool, error) {
	if !service.ready() {
		return false, errors.New("drive: its file isn't open")
	}
	return service.api.Uses(ctx, userID)
}
