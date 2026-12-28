package drive

import (
	"errors"
	"io/fs"
)

// OfficeParts are what the office brings the drive, which serves it beside
// its own screens: the office's web build and its engines' packages. The
// office is a repository of its own (leafen-office), which this one doesn't
// import: the server that has both hands them over (UseOffice,
// internal/servicemount) before it makes the drive.
type OfficeParts struct {
	// Screens is the office's web build, nil in a tree without one, and
	// Missing the page answered in its place.
	Screens fs.FS
	Missing func() []byte
	// Craft is the package that opens Word, Excel and PowerPoint files, and
	// Hangul the one that opens Hangul's.
	Craft, Hangul fs.FS
}

var officeParts OfficeParts

// UseOffice hands the drive the office's parts, once, before New.
func UseOffice(parts OfficeParts) { officeParts = parts }

// errNoOffice is an engine asked for where no office was handed over.
var errNoOffice = errors.New("the office's parts weren't handed to the drive")
