package v3

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// Where someone may put what they bring in: their My Drive, the shared drives
// they add to and folders, found as the drive's own lists find them, so that
// what is shown here is what they would see there.

const bringPlacesMost = 20

// placesAsked is an answer of one of the drive's lists, read here.
type placesAsked struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (answer *placesAsked) Header() http.Header { return answer.header }

func (answer *placesAsked) WriteHeader(status int) { answer.status = status }

func (answer *placesAsked) Write(written []byte) (int, error) { return answer.body.Write(written) }

func askedOf(ctx context.Context, person member, list func(http.ResponseWriter, *http.Request, member), values url.Values, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, Root+"files?"+values.Encode(), nil)
	if err != nil {
		return err
	}
	answer := &placesAsked{header: http.Header{}, status: http.StatusOK}
	list(answer, request, person)
	if answer.status != http.StatusOK {
		return fmt.Errorf("drive: the places to bring files into weren't read: %d %s", answer.status, answer.body.String())
	}
	return json.Unmarshal(answer.body.Bytes(), into)
}

// BringPlaces are where someone may put files, the likeliest first: with
// nothing asked for, their My Drive, the folders they last used and the shared
// drives; with words, what is called by them.
func (api *API) BringPlaces(ctx context.Context, by account.Identity, kind, words string) ([]bringin.Place, error) {
	person, err := api.bringer(ctx, by)
	if err != nil {
		return nil, err
	}
	words = strings.TrimSpace(words)
	korean := strings.HasPrefix(api.languageOf(ctx, person.UserID), "ko")
	mine := map[bool]string{true: "내 드라이브", false: "My Drive"}[korean]
	places := []bringin.Place{}
	if words == "" || strings.Contains(strings.ToLower(mine), strings.ToLower(words)) {
		places = append(places, bringin.Place{ID: person.rootFolderID, Name: mine})
	}
	var shared struct {
		Drives []struct {
			ID, Name     string
			Capabilities struct{ CanAddChildren bool }
		}
	}
	quoted := "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(words) + "'"
	drives := url.Values{"pageSize": {"100"}, "fields": {"drives(id,name,capabilities/canAddChildren)"}}
	if words != "" {
		drives.Set("q", "name contains "+quoted)
	}
	if err := askedOf(ctx, person, api.listDrives, drives, &shared); err != nil {
		return nil, err
	}
	var found struct {
		Files []struct {
			ID, Name, DriveID string
			Parents           []string
			Capabilities      struct{ CanAddChildren bool }
		}
	}
	folders := url.Values{"pageSize": {fmt.Sprint(2 * bringPlacesMost)}, "supportsAllDrives": {"true"}, "includeItemsFromAllDrives": {"true"}, "corpora": {"allDrives"},
		"fields": {"files(id,name,driveId,parents,capabilities/canAddChildren)"}, "q": {"mimeType = '" + FolderType + "' and trashed = false"}}
	if words != "" {
		folders.Set("q", folders.Get("q")+" and name contains "+quoted)
	} else {
		folders.Set("orderBy", "recency desc")
	}
	if err := askedOf(ctx, person, api.listFiles, folders, &found); err != nil {
		return nil, err
	}
	names := map[string]string{person.rootFolderID: mine}
	within := func(id string) (string, error) {
		if name, read := names[id]; read || id == "" {
			return name, nil
		}
		folder, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
		if errors.Is(err, errNotFound) || errors.Is(err, errAppManages) {
			// In a folder they don't see.
			names[id] = ""
			return "", nil
		}
		if err == nil {
			names[id] = folder.Name
		}
		return names[id], err
	}
	for _, drive := range shared.Drives {
		if names[drive.ID] = drive.Name; words != "" && drive.Capabilities.CanAddChildren {
			places = append(places, bringin.Place{ID: drive.ID, Name: drive.Name})
		}
	}
	for _, folder := range found.Files {
		if !folder.Capabilities.CanAddChildren || folder.ID == person.rootFolderID || len(places) >= bringPlacesMost {
			continue
		}
		place := bringin.Place{ID: folder.ID, Name: folder.Name}
		if len(folder.Parents) > 0 {
			if place.Within, err = within(folder.Parents[0]); err != nil {
				return nil, err
			}
		}
		places = append(places, place)
	}
	for _, drive := range shared.Drives {
		if words == "" && drive.Capabilities.CanAddChildren {
			places = append(places, bringin.Place{ID: drive.ID, Name: drive.Name})
		}
	}
	return places, nil
}
