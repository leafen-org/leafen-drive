package thumbs

import (
	"encoding/binary"
	"io"
	"slices"
)

// What a TIFF's list says of its picture is an entry of 12 bytes each: which
// thing it tells, what kind of numbers and how many, and the number itself or,
// where there is no room for them, where in the file they stand.
const (
	tagKind         = 254 // what the picture is of the page: 1 a smaller one of it, 4 its mask
	tagWidth        = 256
	tagHeight       = 257
	tagBits         = 258 // of each sample
	tagCompression  = 259
	tagColours      = 262 // what its samples are: whiteFirst and the ones after it
	tagStrips       = 273 // where the picture's rows are, some in each strip
	tagTurn         = 274 // how the scanner or the camera held it, as in a JPEG's EXIF
	tagSamples      = 277 // how many numbers a pixel has
	tagStripRows    = 278
	tagStripLengths = 279
	tagPlanes       = 284 // 2 where each colour's samples stand apart from the others'
	tagPredictor    = 317 // 2 where a sample is kept as how it differs from the one before
	tagTileWidth    = 322
	tagTileHeight   = 323
	tagTiles        = 324 // where the picture's tiles are, in the strips' place
	tagTileLengths  = 325
	tagInks         = 332 // 2 where its inks aren't cyan, magenta, yellow and black
	tagExtra        = 338 // what the samples past the colours' are: 1 and 2 how clear the pixel is
	tagNumbers      = 339 // 1 where the samples are whole numbers
	tagJPEGTables   = 347 // what the JPEGs a picture is packed as leave out of each

	whiteFirst = 0 // greys, 0 white
	blackFirst = 1 // greys, 0 black
	colourRGB  = 2
	colourInks = 5 // cyan, magenta, yellow and black
	colourYCC  = 6 // light and two of colour, as a photo's JPEG has them

	packedFax3 = 3
	packedFax4 = 4
	packedJPEG = 7

	shorts, longs = 3, 4 // the kinds of numbers an entry has
	entryLength   = 12
)

// compressions are the ways of packing a picture the decoder unpacks.
var compressions = []uint32{0, 1, packedFax3, packedFax4, 5, 8, 32773, 32946}

// scanList is a picture's list as it stands in the file.
type scanList struct {
	order binary.ByteOrder
	lines []byte
	next  uint32 // where the next picture's is, 0 after the last
}

// readList reads the list at a place of the file.
func readList(source io.ReadSeeker, order binary.ByteOrder, at uint32) (scanList, error) {
	var count [2]byte
	if err := readAt(source, int64(at), count[:]); err != nil {
		return scanList{}, err
	}
	lines := make([]byte, int(order.Uint16(count[:]))*entryLength+4)
	if err := readAt(source, int64(at)+2, lines); err != nil {
		return scanList{}, err
	}
	last := len(lines) - 4
	return scanList{order: order, lines: lines[:last], next: order.Uint32(lines[last:])}, nil
}

// written is the list as a file holds it, with none after it.
func (list scanList) written() []byte {
	out := make([]byte, 2, 2+len(list.lines)+4)
	list.order.PutUint16(out, uint16(len(list.lines)/entryLength))
	return append(append(out, list.lines...), 0, 0, 0, 0)
}

// entry is the list's entry for a tag, nil where it has none.
func (list scanList) entry(tag uint16) []byte {
	for line := range slices.Chunk(list.lines, entryLength) {
		if list.order.Uint16(line) == tag {
			return line
		}
	}
	return nil
}

// number is the one number an entry has, otherwise where the list has no
// such entry.
func (list scanList) number(tag uint16, otherwise uint32) uint32 {
	line := list.entry(tag)
	switch {
	case line == nil:
		return otherwise
	case list.order.Uint16(line[2:]) == shorts:
		return uint32(list.order.Uint16(line[8:]))
	}
	return list.order.Uint32(line[8:])
}

// numbers are an entry's, count of them; ErrNone where it has fewer.
func (list scanList) numbers(source io.ReadSeeker, tag uint16, count int) ([]uint32, error) {
	line := list.entry(tag)
	if line == nil || int64(list.order.Uint32(line[4:])) < int64(count) {
		return nil, ErrNone
	}
	each := 4
	switch list.order.Uint16(line[2:]) {
	case shorts:
		each = 2
	case longs:
	default:
		return nil, ErrNone
	}
	held := line[8:]
	if int64(list.order.Uint32(line[4:]))*int64(each) > 4 {
		held = make([]byte, count*each)
		if err := readAt(source, int64(list.order.Uint32(line[8:])), held); err != nil {
			return nil, err
		}
	}
	all := make([]uint32, count)
	for at := range all {
		if each == 2 {
			all[at] = uint32(list.order.Uint16(held[2*at:]))
		} else {
			all[at] = list.order.Uint32(held[4*at:])
		}
	}
	return all, nil
}

// tell makes an entry of the list say one number, where the list has it.
func (list scanList) tell(tag uint16, number uint32) {
	line := list.entry(tag)
	if line == nil {
		return
	}
	list.order.PutUint16(line[2:], longs)
	list.order.PutUint32(line[4:], 1)
	list.order.PutUint32(line[8:], number)
}
