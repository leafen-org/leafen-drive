package thumbs

import (
	"cmp"
	"image"
	"slices"

	"golang.org/x/image/tiff"
)

// scanReading is how a page is read: how large it is as it stands in the
// file, how it is held (turned), the memory that drawing from it takes, and
// what reads it.
type scanReading struct {
	width, height int
	turn          int
	memory        int64
	read          func() (image.Image, error)
}

// first is how the page the file is read by is read.
func (reader *pageFirst) first() (scanReading, error) {
	order := orderOf(reader.head)
	list, err := readList(reader.from, order, order.Uint32(reader.head[4:]))
	if err != nil {
		return scanReading{}, err
	}
	return reader.reading(list)
}

// reading is how the page is read, by what its list says of it. ErrNone for
// a list that isn't a page's own, and a page kept in a way that isn't read
// here: one packed otherwise, or each colour by itself.
func (reader *pageFirst) reading(list scanList) (scanReading, error) {
	samples := list.number(tagSamples, 1)
	if list.number(tagKind, 0)&5 != 0 || list.number(tagPlanes, 1) == 2 && samples > 1 {
		return scanReading{}, ErrNone
	}
	var found scanReading
	var err error
	switch packed := list.number(tagCompression, 1); {
	case packed == packedJPEG:
		found, err = reader.packedReading(list)
	case !slices.Contains(compressions, packed):
		err = ErrNone
	case list.beyondDecoder():
		found, err = reader.samplesReading(list)
	default:
		found, err = reader.plainReading(list)
	}
	if err != nil {
		return scanReading{}, err
	}
	found.turn = 1
	if turn := list.number(tagTurn, 1); turn >= 1 && turn <= 8 {
		found.turn = int(turn)
	}
	return found, nil
}

// plainReading is how the decoder reads a page by itself.
func (reader *pageFirst) plainReading(list scanList) (scanReading, error) {
	config, err := tiff.DecodeConfig(reader)
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return scanReading{}, cmp.Or(reader.failed, ErrNone)
	}
	packed := list.number(tagCompression, 1)
	// Packed as a fax sends a page, by its runs of white and black, with a
	// zero for black: the decoder has the two the other way about.
	negative := (packed == packedFax3 || packed == packedFax4) && list.number(tagColours, whiteFirst) == blackFirst
	return scanReading{width: config.Width, height: config.Height, memory: costOf(config, "tiff", nil), read: func() (image.Image, error) {
		whole, err := tiff.Decode(reader)
		if err != nil {
			return nil, cmp.Or(reader.failed, ErrNone)
		}
		if grey, ok := whole.(*image.Gray); ok && negative {
			negate(grey.Pix)
		}
		return whole, nil
	}}, nil
}

// negate turns samples the other way about: the least the greatest.
func negate(samples []byte) {
	for at, value := range samples {
		samples[at] = ^value
	}
}
