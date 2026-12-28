package v3

import (
	"context"
	"errors"
	"net/http"

	"leafen.org/leafen/leafen-drive/drive/thumbs"
)

// A TIFF is shown as a document's pages are, one after another, to whoever
// may see it: no browser draws one, and a scanner keeps many pages in it.

// writeScanError says why a TIFF's pages can't be drawn.
func writeScanError(response http.ResponseWriter, err error) {
	if errors.Is(err, thumbs.ErrNone) {
		writeNoPreview(response)
		return
	}
	noteFailure(err)
	writeError(response, http.StatusServiceUnavailable, "backendError", "The file's pages can't be drawn now.")
}

func (api *API) scanPages(response http.ResponseWriter, request *http.Request, item *file, blob string) {
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	pages, err := thumbs.ScanPages(content, item.Size.Int64)
	if err != nil {
		writeScanError(response, err)
		return
	}
	answer := seenPagesWire{Pages: make([]seenPageWire, len(pages))}
	for at, page := range pages {
		answer.Pages[at] = seenPageWire{Width: float64(page.Width), Height: float64(page.Height)}
	}
	writeJSON(response, http.StatusOK, written(answer))
}

func (api *API) scanPage(response http.ResponseWriter, request *http.Request, item *file, blob string, page, width int) {
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	ctx, stop := context.WithTimeout(request.Context(), seenWait)
	defer stop()
	pages, err := thumbs.ScanPages(content, item.Size.Int64)
	if err != nil {
		writeScanError(response, err)
		return
	}
	if page >= len(pages) {
		writeNoPreview(response)
		return
	}
	picture, err := thumbs.DrawScan(ctx, content, item.Size.Int64, pages[page], width)
	if err != nil {
		writeScanError(response, err)
		return
	}
	writeSeen(response, request, item, picture.JPEG)
}
