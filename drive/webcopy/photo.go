package webcopy

import (
	"io"
	"strings"

	"leafen.org/leafen/internal/filetraces"
)

// A picture, a film and a sound are copied as what they show and play,
// without what a camera or a program wrote of them (internal/filetraces). Of
// a kind whose writing isn't told from its picture, or one that can't be
// read, the copy has an empty part in its place: a browser draws none of
// those on the page either, and shows the same.

type pictureKind = filetraces.PictureKind

const (
	notPicture = filetraces.NotPicture
	// picturePNG and pictureJPEG are those cut to what a crop shows (crop.go).
	pictureJPEG = filetraces.PictureJPEG
	picturePNG  = filetraces.PicturePNG
	pictureAVIF = filetraces.PictureAVIF

	// pictureHead is how much of a picture tells its kind.
	pictureHead = filetraces.PictureHead
)

var errPicture = filetraces.ErrPicture

func broken(err error) error { return filetraces.Broken(err) }

func kindOfPicture(head []byte) pictureKind { return filetraces.KindOfPicture(head) }

func exifOrientation(tiff []byte) uint16 { return filetraces.Orientation(tiff) }

// copyPicture writes a picture of a kind as it is to be copied.
func copyPicture(kind pictureKind, source io.Reader, out io.Writer) error {
	if kind == filetraces.PictureSVG {
		if _, err := cutPart(source, out, svgRules); err != nil {
			return broken(err)
		}
		return nil
	}
	return filetraces.CopyPicture(kind, source, out)
}

// svgRules copy an SVG drawing without what its program kept of it — what
// it is called and said to be, where it was saved, its scripts — and links
// to its writer's computer.
var svgRules = cutRules{start: func(_ *cut, found *element) verdict {
	if found.prefix == "sodipodi" || found.prefix == "inkscape" || found.name == "metadata" || found.name == "title" || found.name == "desc" || found.name == "script" {
		return drop
	}
	for _, attribute := range found.attributes {
		value := attribute.Value
		if attribute.Name.Space == "sodipodi" || attribute.Name.Space == "inkscape" ||
			attribute.Name.Local == "href" && !strings.HasPrefix(value, "#") && !strings.HasPrefix(value, "data:") && !safeAddress(value) {
			found.without(attribute.Name.Local)
		}
	}
	return keep
}}
