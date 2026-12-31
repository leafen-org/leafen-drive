package drive

// A new Word file has the pages its person made their default in the document
// editor (File › Page setup): the paper, the way it lies, its margins and its
// colour. The editor keeps them with the person's default styles for documents
// (contracts/drive-settings-wire.json, documentStyles), and the blank file is
// given them here, for whoever asks for it (engine_template_language.go).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
)

// defaultPages is a document's pages as the editor keeps them, in points: a
// paper's shorter side and its longer one, and the margins as it lies.
type defaultPages struct {
	Landscape bool       `json:"landscape"`
	Paper     [2]float64 `json:"paper"`
	Margins   struct {
		Top    float64 `json:"top"`
		Bottom float64 `json:"bottom"`
		Left   float64 `json:"left"`
		Right  float64 `json:"right"`
	} `json:"margins"`
	// Colour is RRGGBB, "" for none.
	Colour string `json:"colour"`
}

// The least and the most a paper's side has, and the least room its margins
// leave for words each way, as the document engine takes them.
const leastPaperSide, mostPaperSide, leastPageRoom = 7.2, 1584, 36

var (
	pageColour = regexp.MustCompile(`^[0-9A-F]{6}$`)
	// Where a blank Word file says how big its paper is, how far its words
	// stand from each edge, and where its words begin.
	blankPaper   = regexp.MustCompile(`<w:pgSz\b[^>]*/>`)
	blankMargins = regexp.MustCompile(`<w:pgMar\b[^>]*/>`)
	blankBody    = regexp.MustCompile(`<w:body>`)
	marginSide   = regexp.MustCompile(` w:(top|right|bottom|left)="[^"]*"`)
	// A file's settings say after its zoom that its pages show their colour.
	blankZoom = regexp.MustCompile(`<w:zoom\b[^>]*/>`)
)

// pagesKept reads the default pages of a person's kept document styles; nil
// for none, and for pages no document can have.
func pagesKept(styles string) *defaultPages {
	var kept struct {
		Pages *defaultPages `json:"pages"`
	}
	if styles == "" || json.Unmarshal([]byte(styles), &kept) != nil || kept.Pages == nil {
		return nil
	}
	pages := kept.Pages
	width, height := pages.sides()
	margins := pages.Margins
	for _, side := range pages.Paper {
		if side < leastPaperSide || side > mostPaperSide {
			return nil
		}
	}
	for _, margin := range []float64{margins.Top, margins.Bottom, margins.Left, margins.Right} {
		if margin < 0 {
			return nil
		}
	}
	if width-margins.Left-margins.Right < leastPageRoom || height-margins.Top-margins.Bottom < leastPageRoom {
		return nil
	}
	if !pageColour.MatchString(pages.Colour) {
		pages.Colour = ""
	}
	return pages
}

// sides is the paper's width and height as it lies.
func (pages *defaultPages) sides() (float64, float64) {
	short, long := min(pages.Paper[0], pages.Paper[1]), max(pages.Paper[0], pages.Paper[1])
	if pages.Landscape {
		return long, short
	}
	return short, long
}

// blankWithPages is a blank Word file with a person's default pages; nil where
// it can't be given them.
func blankWithPages(blank []byte, pages *defaultPages) []byte {
	// A file has its lengths in twentieths of a point.
	twips := func(points float64) int { return int(math.Round(points * 20)) }
	return rewriteParts(blank, func(name string, content []byte) ([]byte, bool) {
		switch name {
		case "word/document.xml":
			width, height := pages.sides()
			lies := ""
			if pages.Landscape {
				lies = ` w:orient="landscape"`
			}
			if !blankPaper.Match(content) || !blankMargins.Match(content) {
				return content, false
			}
			content = blankPaper.ReplaceAllLiteral(content, fmt.Appendf(nil, `<w:pgSz w:w="%d" w:h="%d"%s/>`, twips(width), twips(height), lies))
			margins := map[string]float64{"top": pages.Margins.Top, "right": pages.Margins.Right, "bottom": pages.Margins.Bottom, "left": pages.Margins.Left}
			content = blankMargins.ReplaceAllFunc(content, func(all []byte) []byte {
				return marginSide.ReplaceAllFunc(all, func(one []byte) []byte {
					side := string(marginSide.FindSubmatch(one)[1])
					return fmt.Appendf(nil, ` w:%s="%d"`, side, twips(margins[side]))
				})
			})
			if pages.Colour != "" {
				content = blankBody.ReplaceAllLiteral(content, []byte(`<w:background w:color="`+pages.Colour+`"/><w:body>`))
			}
			return content, true
		case "word/settings.xml":
			if at := blankZoom.FindIndex(content); pages.Colour != "" && at != nil {
				return append(append(append([]byte{}, content[:at[1]]...), "<w:displayBackgroundShape/>"...), content[at[1]:]...), true
			}
		}
		return content, false
	})
}

// pagesOf is the pages a person made their default, nil for none and where
// they can't be read: a new file is made all the same.
func (service *Service) pagesOf(ctx context.Context, userID string) *defaultPages {
	data, err := service.opened()
	if err != nil {
		return nil
	}
	var styles string
	if data.DB().QueryRowContext(ctx, `SELECT document_styles FROM user_settings WHERE user_id = ?`, userID).Scan(&styles) != nil {
		return nil
	}
	return pagesKept(styles)
}

// blankFor is a package's blank file as a person starts one, nil where it
// stays as it is: a Word file, a spreadsheet or a presentation in the language
// they read Leafen in, and a Word file with the pages that are their default.
func (service *Service) blankFor(ctx context.Context, userID, name string, blank []byte) []byte {
	var theirs []byte
	if service.checks.Language != nil {
		if code, err := service.checks.Language(ctx, userID); err == nil {
			theirs = blankInLanguage(name, blank, code)
		}
	}
	if name != "blank.docx" {
		return theirs
	}
	if pages := service.pagesOf(ctx, userID); pages != nil {
		if theirs != nil {
			blank = theirs
		}
		if paged := blankWithPages(blank, pages); paged != nil {
			return paged
		}
	}
	return theirs
}
