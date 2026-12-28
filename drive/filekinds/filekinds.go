// Package filekinds is the kinds of file people and rules name at once — a
// document, a spreadsheet, an image —, each by the types its files go by: the
// one list a search of the vault's and a data protection rule's read.
package filekinds

import (
	"slices"
	"strings"
)

// Hangul are the names a Hangul document's type goes by: its files' own, and
// those the word processor that makes them gives them on a computer.
var Hangul = []string{
	"application/x-hwp", "application/hwp+zip", "application/haansofthwp", "application/haansofthwpx",
	"application/vnd.hancom.hwp", "application/vnd.hancom.hwpx",
}

// kinds are each kind's types, by the beginnings of these.
var kinds = map[string][]string{
	"document": append([]string{"application/msword", "application/vnd.ms-word", "application/vnd.openxmlformats-officedocument.wordprocessingml",
		"application/rtf", "text/rtf", "application/vnd.oasis.opendocument.text",
		// Its templates and what its maker's other programs write too, as a rule for documents has always held them.
		"application/vnd.hancom"}, Hangul...),
	"spreadsheet": {"application/vnd.ms-excel", "application/vnd.openxmlformats-officedocument.spreadsheetml", "text/csv",
		"text/tab-separated-values", "application/vnd.oasis.opendocument.spreadsheet"},
	"presentation": {"application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.presentationml",
		"application/vnd.oasis.opendocument.presentation"},
	"pdf": {"application/pdf"}, "image": {"image/"}, "video": {"video/"}, "audio": {"audio/"}, "text": {"text/"},
	"archive": {"application/zip", "application/x-7z", "application/x-rar", "application/vnd.rar", "application/x-tar", "application/gzip"},
}

// Types are the beginnings of the types of a kind of file, as it is named in
// whichever letters, and whether it is one.
func Types(kind string) ([]string, bool) {
	types, known := kinds[strings.ToLower(kind)]
	return slices.Clone(types), known
}
