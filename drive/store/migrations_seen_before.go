package store

// seenBefore keeps in the administrators' log who could open an item before a
// change of its sharing, beside who may after it. What was logged before has
// none, and nothing more is kept of who did it.
const seenBefore = `
ALTER TABLE log_events ADD COLUMN old_visibility TEXT NOT NULL DEFAULT '';
`
