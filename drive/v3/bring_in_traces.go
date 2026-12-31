package v3

import (
	"context"
	"io"
	"strings"
	"sync"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/filetraces"
)

// What a file says of who made it stays behind as it goes to another Leafen
// (internal/filetraces), and what goes along that its sharer may not think of
// is told as they are asked: what is hidden in it, and files that may name their
// maker still. The file here is never changed.

// authorWord stands where a comment or a change named who wrote it, in the
// language of who shares it.
func (api *API) authorWord(ctx context.Context, userID string) (string, error) {
	if api.checks.Language == nil {
		return "Author", nil
	}
	tag, err := api.checks.Language(ctx, userID)
	if err == nil && strings.HasPrefix(tag, "ko") {
		return "작성자", nil
	}
	return "Author", err
}

// withoutTraces is a file as it goes, and its content to close once written.
func (api *API) withoutTraces(ctx context.Context, item takenItem, author string) (*filetraces.Copy, io.Closer, error) {
	content, err := api.openContent(ctx, item.blob)
	if err != nil {
		return nil, nil, err
	}
	copied, err := filetraces.Look(ctx, &archiveReader{from: content}, item.Bytes, author)
	if err != nil {
		content.Close()
		return nil, nil, err
	}
	api.traces.keep(item.blob, copied.Said)
	return copied, content, nil
}

// tellsOf counts what is told of the files that go.
func (api *API) tellsOf(ctx context.Context, tree *takenTree) ([]bringin.Count, error) {
	told := filetraces.Told{}
	for _, item := range tree.items {
		if item.Folder || item.blob == "" {
			continue
		}
		said, known := api.traces.of(item.blob)
		if !known {
			copied, content, err := api.withoutTraces(ctx, item, "")
			if err != nil {
				return nil, err
			}
			content.Close()
			said = copied.Said
		}
		told.Add(said)
	}
	return told.Counts(), nil
}

// tracesSeen is what was told of the contents looked through lately: a content
// never changes, and a folder's are read whole to tell.
type tracesSeen struct {
	sync.Mutex
	said map[string]filetraces.Said
}

const tracesSeenMost = 20000

func (seen *tracesSeen) of(blob string) (filetraces.Said, bool) {
	seen.Lock()
	defer seen.Unlock()
	said, known := seen.said[blob]
	return said, known
}

func (seen *tracesSeen) keep(blob string, said filetraces.Said) {
	seen.Lock()
	defer seen.Unlock()
	if seen.said == nil || len(seen.said) >= tracesSeenMost {
		seen.said = map[string]filetraces.Said{}
	}
	seen.said[blob] = said
}
