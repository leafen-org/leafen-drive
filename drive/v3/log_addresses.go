package v3

import (
	"context"
	"net/netip"
)

// Which address an event of the log was done from. It is kept only while an
// administrator has it on (directory.KeepsAddresses), which is asked as the
// event happens and again as it is written, so that nothing is kept of what
// was done before it was turned on, nor anything more once it is off. The
// rules' log keeps none: it tells what the rules did.

// from is where the request of a context came from, as a member of the drive
// carries it to what they do (member's from).
func (api *API) from(ctx context.Context) func() string {
	return func() string { return api.directory.AddressToKeep(ctx) }
}

// address is where a person's request came from, "" while none is kept, and
// for what the server does by itself.
func (person member) address() string {
	if person.from == nil {
		return ""
	}
	return person.from()
}

// addressToKeep is the address an event is written with.
func (one happening) addressToKeep() string {
	if one.log == logOfRules {
		return ""
	}
	return one.address
}

// forgetAddresses leaves out of events that waited where they were done from,
// where that was turned off meanwhile.
func (api *API) forgetAddresses(ctx context.Context, events []happening) {
	if api.directory.KeepsAddresses(ctx) {
		return
	}
	for at := range events {
		events[at].address = ""
	}
}

// addressPlace is the place an address is one of: of IPv6 its network, whose
// addresses one device takes in turn, so that what one does again there is
// still the same event.
func addressPlace(address string) string {
	at, err := netip.ParseAddr(address)
	if err != nil || at.Is4() {
		return address
	}
	place, err := at.Prefix(64)
	if err != nil {
		return address
	}
	return place.String()
}
