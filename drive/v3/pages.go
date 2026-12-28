package v3

import (
	"context"
	"slices"
)

// Where the drive's items open, as paths of the server's. An address the
// drive gives for an item, whoever it is for — its webViewLink, a notice's,
// an invitation's, a card's in another service — is the one pageOf makes; the
// drive's screens make the links people copy by the same rule (drive-web's
// files/editors.ts pageOf).

// UseOffice tells the API whether the office's editors answer beside the
// drive now; without it none do.
func (api *API) UseOffice(on func(context.Context) bool) {
	api.officeOn = on
}

// pageOf is an item's page: a folder's list; a Word, Excel, PowerPoint or
// Hangul file's in its editor, which opens it to edit, comment on or read as
// each person may, and leads whoever it opens no file for — with no sign-in,
// or no access — to the drive's own page; and any other file's preview, as
// every file's is while the office is off.
func (api *API) pageOf(ctx context.Context, item *file) string {
	for _, editor := range editorApps {
		if slices.Contains(editor.types, item.MimeType) && api.officeOn != nil && api.officeOn(ctx) {
			return editorPage(editor.kind, item.ID)
		}
	}
	return drivePage(item)
}

// editorPage is where a file opens in the editor of a kind.
func editorPage(kind, id string) string { return "/office/" + kind + "/d/" + id + "/edit" }

// drivePage is an item's page among the drive's own screens: where what the
// office shows nothing of is seen, a file's requests, approvals and comments.
func drivePage(item *file) string {
	if item.isFolder() {
		return "/drive/folders/" + item.ID
	}
	return "/drive/file/d/" + item.ID + "/view"
}

// signPage is where a signer signs a file.
func signPage(id string) string { return "/drive/file/d/" + id + "/sign" }
