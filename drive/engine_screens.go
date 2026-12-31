package drive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"leafen.org/leafen/internal/appframe"
)

// The page a package opens a page's file in (engine_openers.go) begins with
// Leafen's own script, as an app's page does (appframe.Came): it tells the
// Leafen page around that it came, and which of its scripts and styles
// didn't, and one that didn't come is opened again there, or said not to
// have. It is among the package's files as it goes out, so that the
// package's hash, the sizes its files are measured by and every way they are
// sent have it so: a browser that keeps the page for good keeps one that
// speaks.

// spokenFiles are a package's files with those pages of theirs so.
type spokenFiles struct {
	fs.FS
	pages map[string]spokenPage
}

type spokenPage struct {
	info spokenInfo
	body []byte
}

// spokenInfo is a page's own but for its size.
type spokenInfo struct {
	fs.FileInfo
	size int64
}

func (info spokenInfo) Size() int64 { return info.size }

// withSpokenPages reads the pages a package's manifest opens files in, and
// answers its files with them so.
func withSpokenPages(files fs.FS) (fs.FS, error) {
	raw, err := fs.ReadFile(files, "leafen-app.json")
	manifest := openerManifest{}
	if err == nil {
		err = json.Unmarshal(raw, &manifest)
	}
	if err != nil {
		return nil, fmt.Errorf("the office's engine package's manifest: %w", err)
	}
	spoken := spokenFiles{FS: files, pages: map[string]spokenPage{}}
	for _, opener := range manifest.Surfaces.FileOpeners {
		name := path.Clean(opener.Entry)
		if _, read := spoken.pages[name]; read || !strings.HasPrefix(name, "ui/") {
			continue
		}
		page, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("the office's engine package's screen: %w", err)
		}
		info, err := fs.Stat(files, name)
		if err != nil {
			return nil, fmt.Errorf("the office's engine package's screen: %w", err)
		}
		page = appframe.WithWritten(page, appframe.Came)
		spoken.pages[name] = spokenPage{info: spokenInfo{FileInfo: info, size: int64(len(page))}, body: page}
	}
	return spoken, nil
}

func (files spokenFiles) Open(name string) (fs.File, error) {
	if page, spoken := files.pages[name]; spoken {
		return openSpokenPage{Reader: bytes.NewReader(page.body), info: page.info}, nil
	}
	return files.FS.Open(name)
}

func (files spokenFiles) Stat(name string) (fs.FileInfo, error) {
	if page, spoken := files.pages[name]; spoken {
		return page.info, nil
	}
	return fs.Stat(files.FS, name)
}

func (files spokenFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(files.FS, name)
	for at, entry := range entries {
		if page, spoken := files.pages[path.Join(name, entry.Name())]; spoken {
			entries[at] = fs.FileInfoToDirEntry(page.info)
		}
	}
	return entries, err
}

// openSpokenPage is such a page as it is read.
type openSpokenPage struct {
	*bytes.Reader
	info spokenInfo
}

func (page openSpokenPage) Stat() (fs.FileInfo, error) { return page.info, nil }
func (openSpokenPage) Close() error                    { return nil }
