package v3

import (
	"archive/zip"
	"errors"
	"io"
	"strconv"

	"leafen.org/leafen/internal/bringin"
)

// How a part of files is written: an archive with its entries stored, each
// file's bytes in one named by its number, and what the items are in the last
// (bringList). An item says which folder it is in by that folder's number,
// which is lower than its own, so there is no way round in a circle and each
// folder is met before what is in it. The first is the item shared.
//
// Whoever made one may have made it by hand, so it is read as if they did:
// no entry is packed, none is there twice or said nowhere, and all of them
// together are no larger than the part is. What the drive writes of the same
// items is the same bytes each time.

const (
	bringListName = "list.json"
	bringFormat   = "leafen.drive.files"
	// bringListMost is the most bytes the list takes, and bringIndexMost the
	// most of an archive read to know its entries.
	bringListMost  = 8 << 20
	bringIndexMost = 4 << 20
)

type bringList struct {
	Format string      `json:"format"`
	Items  []bringItem `json:"items"`
}

// bringItem is an item of a part, by its number: its place in the list, from 1.
type bringItem struct {
	// In is the folder it is in, 0 for the first.
	In     int    `json:"in,omitempty"`
	Name   string `json:"name"`
	Folder bool   `json:"folder,omitempty"`
	Bytes  int64  `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

func bringEntry(number int) string { return "files/" + strconv.Itoa(number) }

// bringPart is a part that was read: its items, and where each file's bytes are.
type bringPart struct {
	items  []bringItem
	opened bringin.Opened
	at     map[int]int64
}

// bytes are a file's, by its number.
func (part *bringPart) bytes(number int) *io.SectionReader {
	return io.NewSectionReader(part.opened, part.at[number], part.items[number-1].Bytes)
}

// counts are how many files and folders it has.
func (part *bringPart) counts() []bringin.Count {
	files, folders := 0, 0
	for _, item := range part.items {
		if item.Folder {
			folders++
		} else {
			files++
		}
	}
	return bringCounts(files, folders)
}

func bringCounts(files, folders int) []bringin.Count {
	counts := []bringin.Count{{Of: "files", N: files}}
	if folders > 0 {
		counts = append(counts, bringin.Count{Of: "folders", N: folders})
	}
	return counts
}

// readBringPart reads a part's list and finds its entries: errBringBroken for
// one that isn't written so, and another error where it couldn't be read.
func readBringPart(opened bringin.Opened) (*bringPart, error) {
	bounded := &boundedReaderAt{from: opened, left: bringIndexMost}
	failed := func() error {
		if bounded.failed != nil && !errors.Is(bounded.failed, io.EOF) {
			return bounded.failed
		}
		return errBringBroken
	}
	archive, err := zip.NewReader(bounded, opened.Size())
	if err != nil || len(archive.File) == 0 || len(archive.File) > bringItemsMost+1 {
		return nil, failed()
	}
	entries, all := map[string]*zip.File{}, uint64(0)
	for _, entry := range archive.File {
		// Each fits in what is left, so their sum can't come round.
		if entry.Method != zip.Store || entry.CompressedSize64 != entry.UncompressedSize64 || entries[entry.Name] != nil ||
			entry.CompressedSize64 > uint64(opened.Size())-all {
			return nil, errBringBroken
		}
		entries[entry.Name], all = entry, all+entry.CompressedSize64
	}
	starts := func(entry *zip.File) (int64, error) {
		at, err := entry.DataOffset()
		if err != nil || at < 0 || at > opened.Size()-int64(entry.CompressedSize64) {
			return 0, failed()
		}
		return at, nil
	}
	said := entries[bringListName]
	if said == nil || said.UncompressedSize64 > bringListMost {
		return nil, errBringBroken
	}
	at, err := starts(said)
	if err != nil {
		return nil, err
	}
	written := make([]byte, said.UncompressedSize64)
	if _, err := opened.ReadAt(written, at); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	var list bringList
	if bringin.ReadJSON(written, &list) != nil || list.Format != bringFormat || len(list.Items) == 0 || len(list.Items) > bringItemsMost {
		return nil, errBringBroken
	}
	part := &bringPart{items: list.Items, opened: opened, at: map[int]int64{}}
	for index, item := range list.Items {
		number := index + 1
		inFolder := number == 1 && item.In == 0 || number > 1 && item.In > 0 && item.In < number && list.Items[item.In-1].Folder
		if !inFolder || blankName(item.Name) {
			return nil, errBringBroken
		}
		entry := entries[bringEntry(number)]
		if !item.Folder {
			// What hides a file's ending stays out of the name it gets here.
			part.items[index].Name = bringin.ShownName(item.Name)
		}
		if item.Folder {
			if entry != nil || item.Bytes != 0 {
				return nil, errBringBroken
			}
			continue
		}
		if entry == nil || item.Bytes < 0 || uint64(item.Bytes) != entry.UncompressedSize64 {
			return nil, errBringBroken
		}
		if part.at[number], err = starts(entry); err != nil {
			return nil, err
		}
	}
	// What the list says nothing of is nothing the drive wrote.
	if len(entries) != len(part.at)+1 {
		return nil, errBringBroken
	}
	return part, nil
}
