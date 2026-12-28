package store

// editsToLeave keeps who had a file open in an editor of Leafen's to change
// it, and till when: whoever loses the file before all they changed is saved
// may leave that with its owner, once (v3/held_left.go). It outlasts the
// token they had it open by, which goes as the window is closed: what they
// changed may still be on its way, or on their device alone.
const editsToLeave = `
CREATE TABLE edits_to_leave (
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	user_id      TEXT NOT NULL,
	expires_time TEXT NOT NULL,
	PRIMARY KEY (file_id, user_id)
) WITHOUT ROWID;
CREATE INDEX edits_to_leave_expires ON edits_to_leave(expires_time);
`
