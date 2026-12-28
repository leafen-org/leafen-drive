package store

// saveNames keeps with each version the name of the save that made it, as the
// office's editors name theirs (v3/editor_save_names.go): an editor whose save
// was taken, and never heard so, is known by it as the version's own when it
// saves again. A version from before, and one made any other way, has none.
const saveNames = `
ALTER TABLE revisions ADD COLUMN save_name TEXT NOT NULL DEFAULT '';
ALTER TABLE purged_revisions ADD COLUMN save_name TEXT NOT NULL DEFAULT '';
`
