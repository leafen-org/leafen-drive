package store

// pdfLetters has the PDFs read again whose words were read before a font's
// letters were told by their numbers in a character collection, as a Mac saves
// a Korean PDF: each such word was read as none, and nothing kept of a file
// says that some of its were. Each is read once, beside the requests that come,
// after the files that came since (v3/search_texts.go), found by the words it
// had until then, those with next to no words first, as a whole Korean one is
// left with; the ZIPs are listed, those that hold a PDF being read again
// (v3/search_misread.go). How long the words are is asked, not what they say,
// so a server with many files starts as soon as before.
const pdfLetters = `
INSERT OR IGNORE INTO text_pending (file_id, retry_after)
	SELECT f.id, strftime('%Y-%m-%dT%H:%M:%fZ', 'now', CASE WHEN octet_length(t.text) < 4096 THEN '+0 seconds' ELSE '+1 seconds' END)
	FROM files f JOIN file_texts t ON t.file_id = f.id WHERE f.head_revision_id IS NOT NULL AND (f.mime_type = 'application/pdf' OR f.name LIKE '%.pdf');
INSERT OR IGNORE INTO texts_doubted (file_id) SELECT id FROM files WHERE head_revision_id IS NOT NULL
	AND (mime_type IN ('application/zip', 'application/x-zip-compressed', 'application/x-zip') OR name LIKE '%.zip')
	ORDER BY modified_time DESC;
`
