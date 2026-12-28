package thumbs

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"strings"

	"golang.org/x/image/draw"
)

// A scanner keeps the pages of one document in one TIFF, a picture after
// another, each with a list of what it is; the first list's place stands in
// the file's first eight bytes. The decoder reads the picture whose list that
// names, so a page is read as the file with another list named first.

const (
	// pagesMost is how many pages of one file are shown.
	pagesMost = 500
	// headLength is a TIFF's first bytes: its byte order, a number that never
	// changes, and where its first list is.
	headLength = 8
)

// ScanPage is one page of a TIFF: its size in pixels as it is seen, and the
// file's first bytes as they name it.
type ScanPage struct {
	Width, Height int
	head          [headLength]byte
}

// IsScan says whether a kind of file is a TIFF, shown page by page.
func IsScan(mimeType string) bool {
	base, _, _ := strings.Cut(mimeType, ";")
	return strings.EqualFold(strings.TrimSpace(base), "image/tiff")
}

// ScanPages lists a TIFF's pages in their order; ErrNone for a file that
// isn't one, or none of whose pages is packed in a way that is read here and
// small enough to be drawn.
func ScanPages(source io.ReadSeeker, size int64) ([]ScanPage, error) {
	return scanPages(source, size, pagesMost)
}

func scanPages(source io.ReadSeeker, size int64, most int) ([]ScanPage, error) {
	if size > MostBytes {
		return nil, ErrNone
	}
	first, order, err := readHead(source)
	if err != nil {
		return nil, err
	}
	var pages []ScanPage
	seen := map[uint32]bool{}
	// A list that names one read before goes round for ever.
	for at := order.Uint32(first[4:]); at != 0 && !seen[at] && len(seen) < 2*pagesMost && len(pages) < most; {
		seen[at] = true
		page := ScanPage{head: first}
		order.PutUint32(page.head[4:], at)
		list, err := readList(source, order, at)
		if errors.Is(err, ErrNone) {
			break // Cut short here: the pages before are whole.
		}
		if err != nil {
			return nil, err
		}
		at = list.next
		reading, err := page.of(source).reading(list)
		if err != nil && !errors.Is(err, ErrNone) {
			return nil, err
		}
		if err != nil || reading.memory > drawing.Load().memory {
			continue
		}
		page.Width, page.Height = reading.width, reading.height
		if reading.turn > 4 {
			page.Width, page.Height = reading.height, reading.width
		}
		pages = append(pages, page)
	}
	if len(pages) == 0 {
		return nil, ErrNone
	}
	return pages, nil
}

// readHead reads a TIFF's first bytes and the order of the bytes in its numbers.
func readHead(source io.ReadSeeker) ([headLength]byte, binary.ByteOrder, error) {
	var first [headLength]byte
	if err := readAt(source, 0, first[:]); err != nil {
		return first, nil, err
	}
	switch string(first[:4]) {
	case "II*\x00", "MM\x00*":
		return first, orderOf(first), nil
	}
	return first, nil, ErrNone
}

// orderOf is the order of the bytes in a TIFF's numbers, as its first say.
func orderOf(first [headLength]byte) binary.ByteOrder {
	if first[0] == 'M' {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

// readAt fills a part of a file; ErrNone where the file ends before it.
func readAt(source io.ReadSeeker, from int64, into []byte) error {
	if _, err := source.Seek(from, io.SeekStart); err != nil {
		return err
	}
	_, err := io.ReadFull(source, into)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrNone
	}
	return err
}

// DrawScan draws one of a TIFF's pages width pixels wide, or as wide as it is
// where that is less.
func DrawScan(ctx context.Context, source io.ReadSeeker, size int64, page ScanPage, width int) (Picture, error) {
	return drawn(ctx, page.of(source), size, func(whole image.Image, turn int) *image.RGBA {
		from := whole.Bounds()
		across := from.Dx()
		if turn > 4 {
			across = from.Dy()
		}
		scale := min(1, float64(max(width, 1))/float64(across))
		reduced := average(whole, from, max(1, int(1/scale)/2))
		if scale == 1 {
			return reduced
		}
		shown := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(from.Dx())*scale+0.5)), max(1, int(float64(from.Dy())*scale+0.5))))
		draw.CatmullRom.Scale(shown, shown.Bounds(), reduced, reduced.Bounds(), draw.Src, nil)
		return shown
	})
}

// of is the file as it reads with the page its first.
func (page ScanPage) of(source io.ReadSeeker) *pageFirst {
	return &pageFirst{from: source, head: page.head, at: -1}
}

// pageFirst reads a file with other first bytes than its own. It is read at
// any place, so that of a file of many pages only the one's own bytes are.
type pageFirst struct {
	from   io.ReadSeeker
	head   [headLength]byte
	at     int64  // where it reads next, below 0 before it is first moved
	list   []byte // a list the page is to be read by in its own's place (retold)
	failed error  // the reader's failure, which the decoder wraps as its own
}

// retoldAt is where such a list is said to stand: past the end of any file read.
const retoldAt = MostBytes

// retold is the file with the page read by another list than its own.
func (reader *pageFirst) retold(list scanList) *pageFirst {
	other := &pageFirst{from: reader.from, head: reader.head, at: -1, list: list.written()}
	list.order.PutUint32(other.head[4:], retoldAt)
	return other
}

func (reader *pageFirst) ReadAt(into []byte, from int64) (int, error) {
	if reader.list != nil && from >= retoldAt {
		n := copy(into, reader.list[min(from-retoldAt, int64(len(reader.list))):])
		if n < len(into) {
			return n, io.EOF
		}
		return n, nil
	}
	if _, err := reader.Seek(from, io.SeekStart); err != nil {
		reader.failed = err
		return 0, err
	}
	n, err := io.ReadFull(reader, into)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return n, io.EOF
	}
	if err != nil && !errors.Is(err, io.EOF) {
		reader.failed = err
	}
	return n, err
}

func (reader *pageFirst) Seek(offset int64, whence int) (int64, error) {
	at, err := reader.from.Seek(offset, whence)
	if err == nil {
		reader.at = at
	}
	return at, err
}

func (reader *pageFirst) Read(into []byte) (int, error) {
	if reader.at < 0 {
		if _, err := reader.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
	}
	n, err := reader.from.Read(into)
	if reader.at < headLength {
		copy(into[:n], reader.head[reader.at:])
	}
	reader.at += int64(n)
	return n, err
}
