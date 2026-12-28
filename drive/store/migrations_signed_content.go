package store

// signedContent keeps what a request's signed PDF holds, by its SHA-256, as it
// is written: a file whose content is another by then is told as changed since
// it was signed (v3/signatures_changed.go).
//
// Of one signed before, it is what the file holds now where that is surely the
// signed PDF: another version than the one sent, under the lock the signing
// put on it, and none came after it was completed. Empty for any other: what
// it was isn't known.
const signedContent = `
ALTER TABLE signature_requests ADD COLUMN signed_sha256 TEXT NOT NULL DEFAULT '';
UPDATE signature_requests SET signed_sha256 = COALESCE((SELECT f.sha256_checksum FROM files f WHERE f.id = signature_requests.file_id
	AND f.head_revision_id <> signature_requests.revision AND json_valid(f.content_restrictions)
	AND json_extract(f.content_restrictions, '$[0].readOnly') = 1 AND json_extract(f.content_restrictions, '$[0].reason') = 'signature'
	AND NOT EXISTS (SELECT 1 FROM revisions r WHERE r.file_id = f.id AND r.received_time > signature_requests.completed_time)), '')
	WHERE status = 'COMPLETED' AND completed_time IS NOT NULL;
`
