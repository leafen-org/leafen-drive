package webcopy

import (
	"archive/zip"
	"io"

	"leafen.org/leafen/internal/filetraces"
)

// A film or a sound a presentation plays is copied as it plays, without
// what a camera or a program wrote of it (internal/filetraces). A kind a
// browser doesn't play, or one that can't be read, is written empty: the page
// plays none of those either.

// copyMedia writes a film or a sound as it plays; one of a kind this
// doesn't copy, as an empty part.
func (file *office) copyMedia(name string, content io.Reader) error {
	cleaned, err := cleanMedia(content)
	if err != nil {
		return err
	}
	entry := file.parts[name]
	return file.writeWhole(name, file.typeOf(name), cleaned, entry != nil && entry.Method == zip.Store)
}

func cleanMedia(read io.Reader) ([]byte, error) { return filetraces.CleanMedia(read) }
