package store

// logAddresses keeps in the administrators' log which address an event was
// done from, for the events since an administrator turned that on
// (directory's log_addresses.go). What was logged before has none.
const logAddresses = `
ALTER TABLE log_events ADD COLUMN ip_address TEXT NOT NULL DEFAULT '';
`
