package store

// vaultComments keeps what comments and replies said before they were changed
// or deleted, of the files something keeps: a comment changed held its new
// words alone. A line outlives its file, as vault_revisions' do, and goes when
// nothing keeps the file any more (forgetVersions).
const vaultComments = `
CREATE TABLE vault_comments (
	id           INTEGER PRIMARY KEY,
	file_id      TEXT NOT NULL,
	comment_id   TEXT NOT NULL,
	reply_id     TEXT NOT NULL DEFAULT '',
	author_id    TEXT NOT NULL,
	content      TEXT NOT NULL,
	written_time TEXT NOT NULL,
	ended_by     TEXT NOT NULL,
	ended_time   TEXT NOT NULL,
	deleted      INTEGER NOT NULL
);
CREATE INDEX vault_comments_file ON vault_comments(file_id, comment_id, reply_id, id);
`
