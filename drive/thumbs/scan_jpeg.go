package thumbs

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"slices"
)

// Many scanners pack a page's strips or its tiles as JPEGs, each a whole one
// but for the tables all share, which the page's list has, and for what its
// numbers are, which the list says too. Each is put together here and read as
// any JPEG is.

const (
	// blocksMost is how many strips or tiles a page may be in: one of a
	// thousand million pixels in tiles of 256 across has fewer.
	blocksMost = 1 << 14
	// tablesMost is how long the shared tables may be, and as much more than
	// its pixels a JPEG may be.
	tablesMost = 64 << 10
)

// packedPage is a page packed as JPEGs: its size and each one's, where they
// are, and what each is to begin with.
type packedPage struct {
	width, height         int
	blockWidth, blockHigh int
	colours               uint32
	places, lengths       []uint32
	begins                []byte
}

func (reader *pageFirst) packedReading(list scanList) (scanReading, error) {
	page := packedPage{width: int(list.number(tagWidth, 0)), height: int(list.number(tagHeight, 0)), colours: list.number(tagColours, whiteFirst)}
	samples, known := colourSamples[page.colours]
	if !known || int(list.number(tagSamples, 1)) != samples || page.width <= 0 || page.height <= 0 || max(page.width, page.height) > 0xFFFF {
		return scanReading{}, ErrNone
	}
	places, lengths := uint16(tagStrips), uint16(tagStripLengths)
	page.blockWidth, page.blockHigh = page.width, int(min(list.number(tagStripRows, 0xFFFFFFFF), uint32(page.height)))
	if across := list.number(tagTileWidth, 0); across != 0 {
		places, lengths = tagTiles, tagTileLengths
		page.blockWidth, page.blockHigh = int(min(across, 0xFFFF)), int(min(list.number(tagTileHeight, 0), 0xFFFF))
	}
	if page.blockHigh == 0 {
		return scanReading{}, ErrNone
	}
	count := page.across() * ((page.height + page.blockHigh - 1) / page.blockHigh)
	if count > blocksMost {
		return scanReading{}, ErrNone
	}
	var err error
	if page.places, err = list.numbers(reader.from, places, count); err != nil {
		return scanReading{}, err
	}
	if page.lengths, err = list.numbers(reader.from, lengths, count); err != nil {
		return scanReading{}, err
	}
	longest := int64(slices.Max(page.lengths))
	if slices.Min(page.lengths) < 2 || longest > int64(page.blockWidth)*int64(page.blockHigh)*4+tablesMost {
		return scanReading{}, ErrNone
	}
	if page.begins, err = beginsWith(reader, list, page.colours); err != nil {
		return scanReading{}, err
	}
	// Each JPEG as it is read, and made of the page's colours where it isn't in
	// a photo's or in grey; and the page they are put together on.
	each, whole := int64(samples), int64(4)
	if page.colours == colourRGB || page.colours == colourInks {
		each += 4
	}
	if samples == 1 {
		whole = 1
	}
	if count == 1 {
		whole = 0
	}
	most := each * int64(page.blockWidth) * int64(page.blockHigh)
	return scanReading{width: page.width, height: page.height, memory: most + longest + whole*int64(page.width)*int64(page.height) + bandsMemory, read: func() (image.Image, error) {
		return page.picture(reader, most)
	}}, nil
}

func (page packedPage) across() int { return (page.width + page.blockWidth - 1) / page.blockWidth }

// beginsWith is what each of a page's JPEGs is to begin with: what its colours
// are, said as such a file says it, and the tables they share.
func beginsWith(reader *pageFirst, list scanList, colours uint32) ([]byte, error) {
	// 0 for colours as they stand, 1 for light and two of colour.
	stand := byte(0)
	if colours == colourYCC {
		stand = 1
	}
	begins := append([]byte("\xFF\xD8\xFF\xEE\x00\x0EAdobe\x00\x64\x00\x00\x00\x00"), stand)
	line := list.entry(tagJPEGTables)
	if line == nil {
		return begins, nil
	}
	length := list.order.Uint32(line[4:])
	if length < 4 || length > tablesMost {
		return nil, ErrNone
	}
	tables := make([]byte, length)
	if err := readAt(reader.from, int64(list.order.Uint32(line[8:])), tables); err != nil {
		return nil, err
	}
	tables, ok := bytes.CutPrefix(tables, []byte("\xFF\xD8"))
	if !ok {
		return nil, ErrNone
	}
	return append(begins, bytes.TrimSuffix(tables, []byte("\xFF\xD9"))...), nil
}

// picture reads the page's JPEGs, each with most bytes of memory at most, and
// puts them together.
func (page packedPage) picture(reader *pageFirst, most int64) (image.Image, error) {
	bounds := image.Rect(0, 0, page.width, page.height)
	var whole draw.Image
	buffer := make([]byte, len(page.begins)+int(slices.Max(page.lengths)))
	for at := range page.places {
		block, err := page.block(reader, buffer, at, most)
		if err != nil {
			return nil, err
		}
		if len(page.places) == 1 {
			return cropped(block, bounds), nil
		}
		if whole == nil {
			whole = page.empty(bounds)
		}
		column, row := at%page.across(), at/page.across()
		place(whole, block, image.Pt(column*page.blockWidth, row*page.blockHigh))
	}
	return whole, nil
}

// empty is the page before its JPEGs are put on it.
func (page packedPage) empty(bounds image.Rectangle) draw.Image {
	switch colourSamples[page.colours] {
	case 1:
		return image.NewGray(bounds)
	case 4:
		return image.NewCMYK(bounds)
	}
	return image.NewRGBA(bounds)
}

// block reads one of the page's JPEGs, put together in buffer. One larger than
// its place, or that takes more memory to read than was kept for it, isn't.
func (page packedPage) block(reader *pageFirst, buffer []byte, at int, most int64) (image.Image, error) {
	whole := append(buffer[:0], page.begins...)
	packed := buffer[len(whole):][:page.lengths[at]]
	if err := readAt(reader.from, int64(page.places[at]), packed); err != nil {
		return nil, err
	}
	if packed[0] != 0xFF || packed[1] != 0xD8 {
		return nil, ErrNone
	}
	whole = append(whole, packed[2:]...)
	config, err := jpeg.DecodeConfig(bytes.NewReader(whole))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > page.blockWidth || config.Height > page.blockHigh ||
		int64(samples(whole)*float64(config.Width*config.Height)) > most+bandsMemory/2 {
		return nil, ErrNone
	}
	block, err := jpeg.Decode(bytes.NewReader(whole))
	if err != nil {
		return nil, ErrNone
	}
	switch drawn := block.(type) {
	case *image.CMYK:
		// The reader has inks the other way about, as a JPEG by itself keeps them.
		negate(drawn.Pix)
	case *image.Gray:
		if page.colours == whiteFirst {
			negate(drawn.Pix)
		}
	}
	return block, nil
}

// cropped is the part of a JPEG that is the page's.
func cropped(block image.Image, bounds image.Rectangle) image.Image {
	if block.Bounds().In(bounds) {
		return block
	}
	if part, ok := block.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return part.SubImage(bounds)
	}
	return block
}

// place puts one of a page's JPEGs where it goes on the page: by its rows
// where both are kept alike, as the drawing of such pictures goes a pixel at a
// time.
func place(whole draw.Image, block image.Image, at image.Point) {
	rows := func(to []byte, toStride int, from []byte, fromStride, pixel int) {
		bounds := whole.Bounds()
		wide, high := min(block.Bounds().Dx(), bounds.Dx()-at.X), min(block.Bounds().Dy(), bounds.Dy()-at.Y)
		for row := range high {
			copy(to[(at.Y+row)*toStride+at.X*pixel:][:wide*pixel], from[row*fromStride:])
		}
	}
	switch to := whole.(type) {
	case *image.Gray:
		if from, ok := block.(*image.Gray); ok {
			rows(to.Pix, to.Stride, from.Pix, from.Stride, 1)
			return
		}
	case *image.CMYK:
		if from, ok := block.(*image.CMYK); ok {
			rows(to.Pix, to.Stride, from.Pix, from.Stride, 4)
			return
		}
	}
	draw.Draw(whole, block.Bounds().Add(at), block, image.Point{}, draw.Src)
}
