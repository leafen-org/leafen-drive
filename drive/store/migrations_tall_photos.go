package store

// tallPhotos lets go of the small pictures of photos more than twice as
// tall as wide, which were kept without their foot: a card shows their middle,
// so each is drawn again when it is next looked at. A page's says no size of
// its own and stays, as does one given with its file.
const tallPhotos = `
DELETE FROM thumbnails WHERE file_id = '' AND key IS NOT NULL AND height > 1120 AND height > 2 * width;
`
