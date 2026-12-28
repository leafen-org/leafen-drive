package signing

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// A signature someone typed is written in a hand, not in a printed face: a
// letter in the first of the hands that has it, those of the name's own
// writing first, and one none of them has in the face the rest of the paper is
// set in (a text no face has whole is its picture). The screens draw the same outlines (Handwriting), so what a signer
// takes as their signature is what the signed file has.

// The hands, each its font file as published, packed, its licence beside it,
// with how much larger than its size its letters are drawn, for all to stand
// alike beside each other. A file takes the outlines of the letters written in
// it alone, never a font.
//
//go:embed hands/*.gz
var packedHands embed.FS

type hand struct {
	file  string
	scale float64
	face  func() (*sfnt.Font, error)
}

var (
	latinHand    = handOf("Caveat.ttf", 1.2)
	koreanHand   = handOf("NanumPenScript-Regular.ttf", 1.2)
	japaneseHand = handOf("Yomogi-Regular.ttf", 0.95)
	chineseHand  = handOf("LongCang-Regular.ttf", 1.1)
)

func handOf(file string, scale float64) *hand {
	return &hand{file, scale, sync.OnceValues(func() (*sfnt.Font, error) {
		packed, err := packedHands.ReadFile("hands/" + file + ".gz")
		if err != nil {
			return nil, err
		}
		unpacked, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(unpacked)
		if err != nil {
			return nil, err
		}
		return sfnt.Parse(data)
	})}
}

// handsFor are the hands a text's letters are looked for in, in order: Chinese
// characters are written as in the language the rest of the name tells.
func handsFor(text string) []*hand {
	kana := strings.ContainsFunc(text, func(letter rune) bool { return unicode.In(letter, unicode.Hiragana, unicode.Katakana) })
	if kana {
		return []*hand{latinHand, koreanHand, japaneseHand, chineseHand}
	}
	return []*hand{latinHand, koreanHand, chineseHand, japaneseHand}
}

// scripts are the writings two hands have letters of, each only some.
var scripts = []*unicode.RangeTable{unicode.Latin, unicode.Han}

// writers are the hands a text is written in, by its letter: those of one
// writing are all in the first hand that has every one of them, where one has,
// so that a name isn't half in one hand and half in another.
func writers(text string) (func(rune) []*hand, error) {
	hands := handsFor(text)
	whole := map[*unicode.RangeTable][]*hand{}
	var buffer sfnt.Buffer
	for _, script := range scripts {
		for _, one := range hands {
			font, err := one.face()
			if err != nil {
				return nil, err
			}
			has, any := true, false
			for _, letter := range text {
				if !unicode.Is(script, letter) {
					continue
				}
				any = true
				if index, err := drawnIn(&buffer, font, letter); err != nil {
					return nil, err
				} else if index == 0 {
					has = false
					break
				}
			}
			if any && has {
				whole[script] = []*hand{one}
				break
			}
		}
	}
	return func(letter rune) []*hand {
		for script, one := range whole {
			if unicode.Is(script, letter) {
				return one
			}
		}
		return hands
	}, nil
}

// Handwriting is a text as a hand writes it: its letters' outlines as an SVG
// path, in thousandths of its size, and the box they stand in.
type Handwriting struct {
	Path             string
	Top, Width, Tall float64
}

// Write is a text in a hand's outlines, false where a letter of it is in no
// face at all: such a text is drawn as its picture.
func Write(text string) (Handwriting, bool, error) {
	drawn, top, tall, whole, err := handed(text)
	if err != nil || !whole {
		return Handwriting{}, false, err
	}
	var path strings.Builder
	open := false
	for _, step := range drawn.steps {
		switch {
		case step.Move:
			if open {
				path.WriteByte('Z')
			}
			open = true
			path.WriteByte('M')
		case len(step.Spots) == 1:
			path.WriteByte('L')
		default:
			path.WriteByte('C')
		}
		for at, spot := range step.Spots {
			if at > 0 {
				path.WriteByte(' ')
			}
			path.WriteString(strconv.Itoa(int(math.Round(spot.X * em))))
			path.WriteByte(' ')
			path.WriteString(strconv.Itoa(int(math.Round(spot.Y * em))))
		}
	}
	if open {
		path.WriteByte('Z')
	}
	return Handwriting{Path: path.String(), Top: top * em, Width: drawn.width * em, Tall: tall * em}, true, nil
}

// The least a line in a hand stands over and under its baseline: a name with
// no tall letter is written no larger than one with some.
const (
	handRise = 0.62
	handFall = 0.18
)

// handed draws a text in its hands, at one unit to the size, with where the box
// its letters stand in begins over the baseline and how tall it is; whole is
// false where a letter is in none of them, nor in the paper's own face.
func handed(text string) (drawn line, top, tall float64, whole bool, err error) {
	printed, err := face()
	if err != nil {
		return line{}, 0, 0, false, err
	}
	text = plain(text)
	hands, err := writers(text)
	if err != nil {
		return line{}, 0, 0, false, err
	}
	var buffer sfnt.Buffer
	at := 0.0
	for _, letter := range text {
		if apart(letter) {
			return line{}, 0, 0, false, nil
		}
		font, index, scale, err := findIn(&buffer, hands(letter), printed, letter)
		if err != nil {
			return line{}, 0, 0, false, err
		}
		if index == 0 {
			return line{}, 0, 0, false, nil
		}
		advance, err := drawn.letter(&buffer, font, index, at, scale)
		if err != nil {
			return line{}, 0, 0, false, err
		}
		at += advance
	}
	high, low, left, right := -handRise, handFall, 0.0, at
	for _, step := range drawn.steps {
		for _, spot := range step.Spots {
			high, low = math.Min(high, spot.Y), math.Max(low, spot.Y)
			left, right = math.Min(left, spot.X), math.Max(right, spot.X)
		}
	}
	// A letter that leans out of its own room keeps it.
	if left < 0 {
		drawn.steps = drawn.placed(Spot{-left, 0}, 1)
	}
	drawn.width = right - left
	return drawn, high, low - high, true, nil
}

// findIn is the first face that has a letter, 0 for its place where none has. One a face has nothing drawn for is not
// in it, but a space.
func findIn(buffer *sfnt.Buffer, hands []*hand, printed *sfnt.Font, letter rune) (*sfnt.Font, sfnt.GlyphIndex, float64, error) {
	for _, one := range hands {
		font, err := one.face()
		if err != nil {
			return nil, 0, 0, err
		}
		if index, err := drawnIn(buffer, font, letter); err != nil {
			return nil, 0, 0, err
		} else if index != 0 {
			return font, index, one.scale, nil
		}
	}
	index, err := drawnIn(buffer, printed, letter)
	return printed, index, 0.8, err
}

func drawnIn(buffer *sfnt.Buffer, font *sfnt.Font, letter rune) (sfnt.GlyphIndex, error) {
	index, err := font.GlyphIndex(buffer, letter)
	if err != nil || index == 0 || unicode.IsSpace(letter) {
		return index, err
	}
	outline, err := font.LoadGlyph(buffer, index, fixed.I(em), nil)
	if err != nil || len(outline) == 0 {
		return 0, err
	}
	return index, nil
}

// signed writes a text someone took as their signature in a place, in a hand:
// as large as the place takes it, in its middle.
func (over *sheet) signed(mark Mark, x, y, width, height float64) {
	words, top, tall, whole, err := handed(mark.Text)
	if err != nil || !whole || words.width == 0 {
		over.fitted(mark.Text, mark.Picture, 0, x, y, width, height)
		return
	}
	size := math.Min(width*signedShare/words.width, height*signedShare/tall)
	from := Spot{x + (width-size*words.width)/2, y + (height-size*tall)/2 - size*top}
	over.paths = append(over.paths, Path{Steps: words.placed(from, size), Fill: &ink})
}

// signedShare is how much of its place a signature takes.
const signedShare = 0.94
