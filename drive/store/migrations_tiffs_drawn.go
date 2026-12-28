package store

// tiffsDrawn lets go of what was kept of a TIFF no small picture could be
// drawn of, as more of them are read now: each is tried again when it is next
// looked at.
const tiffsDrawn = `
DELETE FROM thumbnails WHERE file_id = '' AND key IS NULL
	AND EXISTS (SELECT 1 FROM revisions r WHERE r.blob = thumbnails.blob AND r.mime_type LIKE 'image/tiff%');
`
