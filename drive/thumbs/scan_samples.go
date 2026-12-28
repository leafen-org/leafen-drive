package thumbs

import (
	"cmp"
	"encoding/binary"
	"image"
	"slices"

	"golang.org/x/image/tiff"
)

// A page for print is kept in inks — cyan, magenta, yellow and black — and a
// page of any colours may have samples past them, a mask its maker keeps with
// it. The decoder has neither, and unpacks them all the same: told that the
// page is of greys, as many times as wide as a pixel has samples, it gives
// the samples as they are, and they are made a picture here.

// colourSamples is how many of a pixel's samples are its colour.
var colourSamples = map[uint32]int{whiteFirst: 1, blackFirst: 1, colourRGB: 3, colourInks: 4, colourYCC: 3}

// beyondDecoder says whether a page is one the decoder has no colours for:
// one in inks, or with samples past its colours other than how clear a pixel
// of red, green and blue is.
func (list scanList) beyondDecoder() bool {
	colours, samples := list.number(tagColours, whiteFirst), int(list.number(tagSamples, 1))
	if extra := list.number(tagExtra, 0); colours == colourRGB && samples == 4 && (extra == 1 || extra == 2) {
		return false
	}
	return colours == colourInks || (colours == colourRGB || colours == blackFirst || colours == whiteFirst) && samples > colourSamples[colours]
}

// samplesMost is how many samples a pixel may have: its colours', and as many
// more as a program for pictures keeps with them.
const samplesMost = 32

func (reader *pageFirst) samplesReading(list scanList) (scanReading, error) {
	colours, samples := list.number(tagColours, whiteFirst), list.number(tagSamples, 1)
	width, height, tile := list.number(tagWidth, 0), list.number(tagHeight, 0), list.number(tagTileWidth, 0)
	packed, predictor := list.number(tagCompression, 1), list.number(tagPredictor, 1)
	if samples < uint32(colourSamples[colours]) || samples > samplesMost || width == 0 || height == 0 || max(width, height, tile) > 1<<24 ||
		packed == packedFax3 || packed == packedFax4 || predictor > 2 || list.number(tagInks, 1) == 2 {
		return scanReading{}, ErrNone
	}
	bits, err := list.numbers(reader.from, tagBits, int(samples))
	if err != nil {
		return scanReading{}, err
	}
	if bits[0] != 8 && bits[0] != 16 || slices.ContainsFunc(bits, func(of uint32) bool { return of != bits[0] }) {
		return scanReading{}, ErrNone
	}
	greys := scanList{order: list.order, lines: slices.Clone(list.lines)}
	greys.tell(tagWidth, width*samples)
	greys.tell(tagTileWidth, tile*samples)
	greys.tell(tagBits, bits[0])
	greys.tell(tagColours, blackFirst)
	greys.tell(tagSamples, 1)
	greys.tell(tagPredictor, 1)
	told := reader.retold(greys)
	if _, err := tiff.DecodeConfig(told); err != nil {
		return scanReading{}, cmp.Or(told.failed, ErrNone)
	}
	page := sampledPage{width: int(width), height: int(height), colours: colours, samples: int(samples), bytes: int(bits[0] / 8)}
	if predictor == 2 {
		page.across = int(cmp.Or(tile, width))
	}
	return scanReading{width: page.width, height: page.height, memory: int64(width)*int64(height)*int64(page.samples*page.bytes) + bandsMemory, read: func() (image.Image, error) {
		whole, err := tiff.Decode(told)
		if err != nil {
			return nil, cmp.Or(told.failed, ErrNone)
		}
		switch greys := whole.(type) {
		case *image.Gray:
			return page.picture(greys.Pix), nil
		case *image.Gray16:
			return page.picture(greys.Pix), nil
		}
		return nil, ErrNone
	}}, nil
}

// sampledPage is a page whose samples are unpacked: how many of bytes each a
// pixel has, and, where a sample is kept as how it differs from the pixel's
// before, how many pixels go across before that starts anew.
type sampledPage struct {
	width, height  int
	colours        uint32
	samples, bytes int
	across         int
}

// picture makes the samples a picture, in the memory they are in: each pixel
// takes no more of it than its samples did.
func (page sampledPage) picture(pix []byte) image.Image {
	pixel, row := page.samples*page.bytes, page.width*page.samples*page.bytes
	if page.across > 0 {
		for from := 0; from < len(pix); from += row {
			for part := range slices.Chunk(pix[from:from+row], page.across*pixel) {
				summed(part, page.samples, page.bytes)
			}
		}
	}
	bounds, kept := image.Rect(0, 0, page.width, page.height), colourSamples[page.colours]
	if page.colours == colourRGB {
		kept = 4
	}
	for at := range page.width * page.height {
		from, to := pix[at*pixel:], pix[at*kept:]
		for one := range min(kept, page.samples) {
			to[one] = from[one*page.bytes]
		}
		if page.colours == colourRGB {
			to[3] = 0xFF
		}
	}
	pix = pix[:page.width*page.height*kept]
	switch page.colours {
	case colourInks:
		return &image.CMYK{Pix: pix, Stride: page.width * kept, Rect: bounds}
	case colourRGB:
		return &image.RGBA{Pix: pix, Stride: page.width * kept, Rect: bounds}
	case whiteFirst:
		negate(pix)
	}
	return &image.Gray{Pix: pix, Stride: page.width * kept, Rect: bounds}
}

// summed is a run of pixels, each sample kept as how it differs from the
// pixel's before, as they are.
func summed(run []byte, samples, bytes int) {
	if bytes == 1 {
		for at := samples; at < len(run); at++ {
			run[at] += run[at-samples]
		}
		return
	}
	for at := 2 * samples; at+1 < len(run); at += 2 {
		binary.BigEndian.PutUint16(run[at:], binary.BigEndian.Uint16(run[at:])+binary.BigEndian.Uint16(run[at-2*samples:]))
	}
}
