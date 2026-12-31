package v3

import "time"

// What the drive does on its own time waits while the server holds its work
// (account.Checks.WorkHeld): its data went on at another server, it follows
// one as its standby, or its standby may have taken over. That server tells
// the channels, goes on with the imports, takes up who came into the
// company's groups and tends the drive, from the same data: done here too, a
// program outside was told of each change twice, by two servers that count
// their messages apart, and an import went on in data nobody reads any more
// (2026-12-31). The data goes from a server only once it holds its work, so
// asking is enough: each asks as it begins a turn and again before each thing
// it sends or writes for good, and goes on from where it was once the server
// may again.

// heldLook is how often held work looks whether it may go on.
const heldLook = 2 * time.Second

// workHeld says the server's work is another's now.
func (api *API) workHeld() bool { return api.checks.WorkHeld != nil && api.checks.WorkHeld() }

// unheld waits while it is; it is false once there is to be no more work, as
// the drive's file closes.
func (api *API) unheld() bool {
	var stopping, closed <-chan struct{}
	if opening := api.teller.opening; opening != nil {
		stopping, closed = opening.Stopping(), opening.Done()
	}
	for api.workHeld() {
		select {
		case <-time.After(heldLook):
		case <-stopping:
			return false
		case <-closed:
			return false
		}
	}
	return true
}
