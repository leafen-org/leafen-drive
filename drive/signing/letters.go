package signing

import (
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"

	"leafen.org/leafen/internal/hangulfont"
)

// Words are drawn as shapes: each letter's outline, filled, so the PDF needs
// no font of its own and reads the same wherever it is opened. The face is
// Noto Sans KR, which has Korean, Latin with its accents, kana and the
// commoner Chinese characters; a text with a letter it lacks — a rarer
// character, an emoji — is drawn as the picture its writer's browser made
// of it (Mark.Picture). Where there is none, as of a request an agent made,
// a letter it lacks is one of the hands' (hands.go), and those of no face are
// "…": a letter is never an empty box, which says nothing of what it was.

// em is the units a letter's outline is read in.
const em = 1000

// face is the parsed font, read once.
var face = sync.OnceValues(func() (*sfnt.Font, error) {
	data, err := hangulfont.Regular()
	if err != nil {
		return nil, err
	}
	return sfnt.Parse(data)
})

// plain is a text as its letters are drawn: a letter kept in its parts, as a
// Mac names its files, is the one they make, and what only steers those beside
// it — a joiner, a direction, a break — is left out.
func plain(text string) string {
	return strings.Map(func(letter rune) rune {
		if unicode.Is(unicode.Cf, letter) || unicode.Is(unicode.Variation_Selector, letter) {
			return -1
		}
		return letter
	}, norm.NFC.String(text))
}

// apart says whether a letter is a part of one that has no whole: a mark on the
// letter before it, or one of the parts of an old Korean one. It takes more to
// draw than its outline set after that letter's.
func apart(letter rune) bool {
	return unicode.Is(unicode.M, letter) || letter >= 0x1100 && letter <= 0x11FF || letter >= 0xA960 && letter <= 0xA97F || letter >= 0xD7B0 && letter <= 0xD7FF
}

// HasLetters says whether the face has every letter of a text.
func HasLetters(text string) bool {
	parsed, err := face()
	if err != nil {
		return false
	}
	var buffer sfnt.Buffer
	for _, letter := range plain(text) {
		if index, err := parsed.GlyphIndex(&buffer, letter); err != nil || index == 0 || apart(letter) {
			return false
		}
	}
	return true
}

// Writable is a text as it can be drawn with no picture of it: what no face has
// stands as "…", and whole is false where some of it does, or where nothing of
// it is seen.
func Writable(text string) (said string, whole bool) {
	printed, err := face()
	if err != nil {
		return "", false
	}
	text, whole = plain(text), true
	hands := handsFor(text)
	var buffer sfnt.Buffer
	var written strings.Builder
	left := false // whether the letters just before were left out
	gap := ""     // the spaces since, which are of what was left out if more is
	for _, letter := range text {
		if left && unicode.IsSpace(letter) {
			gap += string(letter)
			continue
		}
		if _, index, _, err := printedIn(&buffer, printed, hands, letter); err != nil || index == 0 {
			if !left {
				written.WriteString("…")
			}
			left, whole, gap = true, false, ""
			continue
		}
		written.WriteString(gap)
		written.WriteRune(letter)
		left, gap = false, ""
	}
	said = written.String()
	return said, whole && strings.TrimSpace(said) != ""
}

// printedIn is the face a letter of a printed line is drawn in: the face, or
// where it lacks the letter the first of the hands that has it; 0 for its place
// where none has.
func printedIn(buffer *sfnt.Buffer, printed *sfnt.Font, hands []*hand, letter rune) (*sfnt.Font, sfnt.GlyphIndex, float64, error) {
	if apart(letter) {
		return nil, 0, 0, nil
	}
	if index, err := printed.GlyphIndex(buffer, letter); err != nil || index != 0 {
		return printed, index, 1, err
	}
	for _, one := range hands {
		font, err := one.face()
		if err != nil {
			return nil, 0, 0, err
		}
		if index, err := drawnIn(buffer, font, letter); err != nil || index != 0 {
			return font, index, one.scale, err
		}
	}
	return nil, 0, 0, nil
}

// line is a text as its letters' shapes at one unit to the em, from its
// baseline's start, y down, how wide it is, and where each letter ends.
type line struct {
	steps []Step
	width float64
	ends  []float64
}

// shaped draws a text's letters one after another, as Writable has them.
func shaped(text string) (line, error) {
	printed, err := face()
	if err != nil {
		return line{}, err
	}
	text, _ = Writable(text)
	hands := handsFor(text)
	var buffer sfnt.Buffer
	var drawn line
	at := 0.0
	for _, letter := range text {
		font, index, scale, err := printedIn(&buffer, printed, hands, letter)
		if err != nil {
			return line{}, err
		}
		if index == 0 {
			continue
		}
		advance, err := drawn.letter(&buffer, font, index, at, scale)
		if err != nil {
			return line{}, err
		}
		at += advance
		drawn.ends = append(drawn.ends, at)
	}
	drawn.width = at
	return drawn, nil
}

// letter adds a face's letter at a spot along the line, drawn as much larger
// than its size as scale says, and answers how far the next stands from it.
func (drawn *line) letter(buffer *sfnt.Buffer, parsed *sfnt.Font, index sfnt.GlyphIndex, at, scale float64) (float64, error) {
	size := fixed.I(em)
	outline, err := parsed.LoadGlyph(buffer, index, size, nil)
	if err != nil {
		return 0, err
	}
	drawn.trace(outline, at, scale)
	advance, err := parsed.GlyphAdvance(buffer, index, size, font.HintingNone)
	return units(advance) / em * scale, err
}

func units(value fixed.Int26_6) float64 { return float64(value) / 64 }

// trace adds a letter's outline, its size times scale, moved right by at.
func (drawn *line) trace(outline sfnt.Segments, at, scale float64) {
	spot := func(p fixed.Point26_6) Spot { return Spot{at + units(p.X)/em*scale, units(p.Y) / em * scale} }
	var from Spot
	for _, segment := range outline {
		switch segment.Op {
		case sfnt.SegmentOpMoveTo:
			from = spot(segment.Args[0])
			drawn.steps = append(drawn.steps, Step{Move: true, Spots: []Spot{from}})
		case sfnt.SegmentOpLineTo:
			from = spot(segment.Args[0])
			drawn.steps = append(drawn.steps, Step{Spots: []Spot{from}})
		case sfnt.SegmentOpQuadTo:
			to := spot(segment.Args[1])
			drawn.steps = append(drawn.steps, bend(from, spot(segment.Args[0]), to))
			from = to
		case sfnt.SegmentOpCubeTo:
			from = spot(segment.Args[2])
			drawn.steps = append(drawn.steps, Step{Spots: []Spot{spot(segment.Args[0]), spot(segment.Args[1]), from}})
		}
	}
}

// bend is a curve with one pull as the curve with two a PDF has.
func bend(from, pull, to Spot) Step {
	return Step{Spots: []Spot{
		{from.X + 2*(pull.X-from.X)/3, from.Y + 2*(pull.Y-from.Y)/3},
		{to.X + 2*(pull.X-to.X)/3, to.Y + 2*(pull.Y-to.Y)/3}, to}}
}

// placed is the line's shape from a spot on its baseline, at a size.
func (drawn line) placed(at Spot, size float64) []Step {
	steps := make([]Step, len(drawn.steps))
	for index, step := range drawn.steps {
		spots := make([]Spot, len(step.Spots))
		for each, spot := range step.Spots {
			spots[each] = Spot{at.X + size*spot.X, at.Y + size*spot.Y}
		}
		steps[index] = Step{Move: step.Move, Spots: spots}
	}
	return steps
}
