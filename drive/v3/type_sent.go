package v3

import (
	"bytes"
	"context"
	"path"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-drive/drive/filekinds"
)

// typeGiven is the type of what a request puts in: the one it says the item
// is of, as it stands; else the one its bytes were sent as (typeSent); else,
// where it tells none, what the name and the bytes say (typeFor), which it
// says is guessed. The name is the one the request says, or, for a new version
// (id) whose request says none, the item's.
func (api *API) typeGiven(ctx context.Context, id string, wanted metadata, sent string, head []byte) (mimeType string, guessed bool) {
	name := ""
	switch {
	case wanted.Name != nil:
		name = *wanted.Name
	case wanted.OriginalFilename != nil:
		name = *wanted.OriginalFilename
	case id != "":
		// Not there, or not theirs: the write that follows refuses it.
		_ = api.store.DB().QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, id).Scan(&name)
	}
	if wanted.MimeType != nil && *wanted.MimeType != "" {
		mimeType = *wanted.MimeType
	} else {
		mimeType = typeSent(name, sent, head)
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		return typeFor(name, head), true
	}
	return mimeType, false
}

// claimed are the types a computer gives files that are of another: a browser
// asks the computer what a name's ending is, and a program that opens files of
// that ending may have said its own type for them. So are rows written as text
// sent as a workbook, where a spreadsheet program is there, and rich text as a
// document of a word processor's.
var claimed = map[string][]string{
	officeTypes[".xls"]: {".csv", ".tsv"},
	officeTypes[".doc"]: {".rtf"},
}

// compound begins the files those types are really of.
var compound = []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")

// typeSent is the type of content sent as one: that type, but for a file whose
// name says another where the computer claims its ending and its bytes don't
// bear the claim out.
func typeSent(name, sent string, head []byte) string {
	ending := strings.ToLower(path.Ext(name))
	if slices.Contains(claimed[sent], ending) && !bytes.HasPrefix(head, compound) {
		return officeTypes[ending]
	}
	return sent
}

// hangulTypes are the names a Hangul document's type goes by.
var hangulTypes = filekinds.Hangul
