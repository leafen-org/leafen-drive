package store

// misreadWords has the text files and the ZIPs looked at again whose words
// were read while UTF-16 without its mark, Japanese Shift_JIS and Chinese GBK
// weren't told: kept as they were read then, no search finds them. Which of
// them those are their kept words tell, looked at beside the requests that
// come once the server is on (v3/search_misread.go), the last changed first,
// and only those are read again. Here they are only listed, by what each is
// and not by its words, so a server with many files starts as soon as before.
const misreadWords = `
CREATE TABLE texts_doubted (
	seq     INTEGER PRIMARY KEY,
	file_id TEXT NOT NULL UNIQUE REFERENCES files(id) ON DELETE CASCADE
);
INSERT INTO texts_doubted (file_id) SELECT id FROM files WHERE head_revision_id IS NOT NULL
	AND (mime_type LIKE 'text/%' OR mime_type IN ('application/json', 'application/xml') OR mime_type LIKE '%+json' OR mime_type LIKE '%+xml'
		OR mime_type IN ('application/zip', 'application/x-zip-compressed', 'application/x-zip') OR name LIKE '%.zip')
	ORDER BY modified_time DESC;
`
