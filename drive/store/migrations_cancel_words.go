package store

// cancelWords keeps what whoever canceled a request for signatures wrote to the
// others in it, with the step it was written at (v3/signature_sign.go). What
// was canceled before has nothing written.
const cancelWords = `
ALTER TABLE signature_log ADD COLUMN message TEXT NOT NULL DEFAULT '';
`
