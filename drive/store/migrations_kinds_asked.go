package store

// kindsAsked has the data protection rules asked again of the files that are
// of the kinds they name — documents and spreadsheets — and weren't taken for
// ones when they were looked at: a rule is asked of a file as it changes, and
// of every file only as a rule does.
const kindsAsked = `
INSERT INTO protection_pending (file_id)
	SELECT id FROM files
	WHERE (mime_type IN ('application/hwp+zip', 'text/rtf', 'text/tab-separated-values') OR mime_type LIKE 'application/vnd.ms-word%')
		AND EXISTS (SELECT 1 FROM protection_rules WHERE state = 'ACTIVE' AND condition LIKE '%matches\_mime\_types%' ESCAPE '\')
	ON CONFLICT (file_id) DO UPDATE SET times = times + 1;
`
