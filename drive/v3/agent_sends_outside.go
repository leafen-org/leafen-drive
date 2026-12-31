package v3

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Where a request an agent makes would put words or a file is outside the
// organization when someone there can open it: a file or a folder anyone has
// a link to, or one shared with a person outside. An agent that read what came
// from outside asks its person before it writes there (app.Service's
// AgentSends), whatever the route: a change of the file, its rows, a comment, a
// new file in the folder or a copy into it, and the same through the drive as
// a WebDAV disk. So it does before a question to a presentation's audience that
// anyone may be in, an approval asked of someone outside, and a request for
// access that one is told of; and what an import brings into such a folder.
// Opening one to them asks by itself (AgentAsks). And a channel (channels.go)
// has the server call an address as things change here, whoever may open them.

// quietOnFile are what is done to a file by the end of its route that puts no
// one's words in it, or asks by itself. An editor opened reads alone while its
// saves would have asked (heldInside).
var quietOnFile = []string{"editor", "permissions", "accessproposals", "accessProposals", "approvals", "editNotifications", "leafenReport", "watch", "listLabels"}

// AgentSends says which items people outside the organization can open a
// request would write in.
func (api *API) AgentSends(request *http.Request) ([]account.OutsidePlace, error) {
	disk := strings.HasPrefix(request.URL.Path, DavRoot)
	if !disk && request.Method != http.MethodPost && request.Method != http.MethodPut && request.Method != http.MethodPatch {
		return nil, nil
	}
	if strings.HasSuffix(strings.TrimRight(request.URL.Path, "/"), "/watch") {
		return watchedFrom(request)
	}
	if rest, moves := strings.CutPrefix(request.URL.Path, MigrationsPath); moves && !strings.Contains(strings.Trim(rest, "/"), "/") {
		return api.movedTo(request)
	}
	named, err := writtenItems(request)
	if err != nil {
		return nil, err
	}
	identity, ok := account.FromRequest(request)
	if !ok {
		return nil, nil
	}
	ctx, places := request.Context(), []account.OutsidePlace{}
	if parts := strings.Split(strings.TrimPrefix(request.URL.Path, Root), "/"); request.Method == http.MethodPost && len(parts) == 3 {
		switch {
		case parts[0] == "audience" && parts[2] == "questions":
			return api.askedOutside(ctx, parts[1])
		case parts[0] == "files" && parts[2] == "accessproposals":
			return api.keptOutside(ctx, parts[1])
		case parts[0] == "files" && parts[2] == "audienceSessions":
			if places, err := api.asksOutside(request, identity, parts[1]); err != nil || len(places) > 0 {
				return places, err
			}
		case parts[0] == "files" && parts[2] == "approvals:start":
			if places, err = api.reviewsOutside(request, identity); err != nil {
				return nil, err
			}
		}
	}
	brings := strings.HasPrefix(request.URL.Path, ImportPath+"imports")
	if len(named) == 0 && !disk && !brings {
		return places, nil
	}
	person, err := api.join(ctx, identity)
	if err != nil {
		return nil, err
	}
	if brings {
		if named, err = api.broughtInto(request, person); err != nil {
			return nil, err
		}
	}
	if disk {
		if named, err = api.davWritten(ctx, person, request); err != nil {
			return nil, err
		}
	}
	for _, id := range named {
		item, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
		if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, errAppManages) || errors.Is(err, sql.ErrNoRows) {
			// The handler refuses it in its own words.
			continue
		}
		if err != nil {
			return nil, err
		}
		// A move, or a change of the item itself, is of its name and place.
		read, err := api.readAt(ctx, api.store.DB(), item, request.Method == "MOVE" || request.Method == http.MethodPatch && strings.HasPrefix(request.URL.Path, Root))
		if err != nil {
			return nil, err
		}
		places = append(places, read...)
	}
	return places, nil
}

// davWritten are the items a WebDAV request writes in: the file its path
// names or the folder a new one goes in, and where a move or a copy puts it.
// What is moved is read under its new name where it is, too.
func (api *API) davWritten(ctx context.Context, person member, request *http.Request) ([]string, error) {
	paths := [][]string{}
	switch request.Method {
	case http.MethodPut, "MKCOL":
		paths = append(paths, davSegments(request.URL.Path))
	case "COPY", "MOVE":
		if request.Method == "MOVE" {
			paths = append(paths, davSegments(request.URL.Path))
		}
		if to, err := url.Parse(request.Header.Get("Destination")); err == nil && strings.HasPrefix(to.Path, DavRoot) {
			paths = append(paths, davSegments(to.Path))
		}
	}
	named := []string{}
	for _, segments := range paths {
		if len(segments) < 2 || davJunk(segments[len(segments)-1]) {
			continue
		}
		node, found, err := api.davResolve(ctx, api.store.DB(), person, segments)
		if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, sql.ErrNoRows) {
			// The handler refuses it in its own words.
			continue
		}
		if err != nil {
			return nil, err
		}
		if found {
			if node.kind == "item" {
				named = append(named, node.item.ID)
			}
			continue
		}
		named = append(named, node.folder)
		// A file taking the name of a document just set aside is that document's save.
		if gone, recent := davLast(person.UserID, node.folder, node.name); recent && request.Method == "MOVE" {
			named = append(named, gone.id)
		}
	}
	return named, nil
}

// heldInside has what a sign-in kept writes by itself, with no one there to
// ask, write nothing people outside open while its requests would be asked
// about (account.Checks.MaySendOutside): the person is marked so, and only
// reads a file shared outside.
func (api *API) heldInside(ctx context.Context, q querier, person *member, signIn string, item *file, role string) (string, error) {
	if api.checks.MaySendOutside == nil || signIn == "" {
		return role, nil
	}
	may, err := api.checks.MaySendOutside(ctx, signedInAs(person.UserID, signIn))
	if err != nil || may {
		return role, err
	}
	person.heldInside = true
	if out, err := api.readOutside(ctx, q, item); err != nil || !out {
		return role, err
	}
	return "reader", nil
}

// watchedFrom is the address a channel would be told at.
func watchedFrom(request *http.Request) ([]account.OutsidePlace, error) {
	wanted := channelWire{}
	if request.Body == nil {
		return nil, nil
	}
	if err := json.NewDecoder(request.Body).Decode(&wanted); err != nil || wanted.Address == "" {
		// What doesn't read is the handler's to refuse.
		return nil, nil
	}
	return []account.OutsidePlace{{ID: wanted.Address, Name: wanted.Address, Told: true}}, nil
}

// askedOutside is the presentation a question asked in a session is shown with,
// where anyone may be in its audience.
func (api *API) askedOutside(ctx context.Context, code string) ([]account.OutsidePlace, error) {
	title, open := "", false
	session, err := scanAudience(api.store.DB().QueryRowContext(ctx, audienceSessionSelect+` WHERE code = ?`, strings.ToLower(code)))
	if err == nil {
		open = session.audience == audienceAnyone
		err = api.store.DB().QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, session.fileID).Scan(&title)
	}
	if errors.Is(err, sql.ErrNoRows) || err == nil && !open {
		return nil, nil
	}
	return []account.OutsidePlace{{ID: "audience/" + session.id, Name: title, Shown: true}}, err
}

// asksOutside is a presentation a session is begun of that takes anyone in, as
// they read its title and what is asked, besides whoever opens the file.
func (api *API) asksOutside(request *http.Request, identity account.Identity, id string) ([]account.OutsidePlace, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	wanted, ctx := audienceSessionStartWire{}, request.Context()
	if json.Unmarshal(body, &wanted) != nil || wanted.Audience != audienceAnyone {
		return nil, nil
	}
	person, err := api.join(ctx, identity)
	if err != nil {
		return nil, err
	}
	item, _, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, errAppManages) {
		// The handler refuses it in its own words.
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return []account.OutsidePlace{{ID: "audience of " + id, Name: item.Name, Shown: true}}, nil
}

// asked are all whom an approval is asked of: as it starts, and those added to
// it or put in another's place.
func (wanted approvalStartWire) asked() []string {
	people := slices.Clone(wanted.ReviewerEmails)
	for _, one := range wanted.AddReviewers {
		people = append(people, one.AddedReviewerEmail)
	}
	for _, one := range wanted.ReplaceReviewers {
		people = append(people, one.AddedReviewerEmail)
	}
	return people
}

// reviewsOutside are the people from outside an approval is asked of: they are
// sent what is said with it, whether they open the file or not.
func (api *API) reviewsOutside(request *http.Request, identity account.Identity) ([]account.OutsidePlace, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	wanted, ctx := approvalStartWire{}, request.Context()
	if json.Unmarshal(body, &wanted) != nil {
		// What doesn't read is the handler's to refuse.
		return nil, nil
	}
	person, err := api.join(ctx, identity)
	if err != nil {
		return nil, err
	}
	places := []account.OutsidePlace{}
	for _, named := range wanted.asked() {
		id, found, err := api.personFor(ctx, person, named)
		if err == nil && found {
			found, err = api.isOutside(ctx, id)
		}
		if err != nil {
			return nil, err
		} else if found {
			places = append(places, account.OutsidePlace{ID: id, Name: named})
		}
	}
	return places, nil
}

// broughtInto is the folder an import puts what it brings in: its own, once it
// has one, or where it makes that.
func (api *API) broughtInto(request *http.Request, person member) ([]string, error) {
	ctx, refusal := request.Context(), &apiError{}
	parent, folder := "", ""
	id, what, _ := strings.Cut(strings.Trim(strings.TrimPrefix(request.URL.Path, ImportPath+"imports"), "/"), "/")
	if what == "stop" || what == "shares" {
		// Its shares are asked about by themselves (AgentAsks).
		return nil, nil
	}
	if id != "" {
		one, err := api.importOf(ctx, api.store.DB(), person, id)
		if errors.As(err, &refusal) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		if parent = one.parentID; one.made {
			folder = one.folderID
		}
	} else {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		wanted := importInput{}
		if json.Unmarshal(body, &wanted) != nil {
			return nil, nil
		}
		parent, folder, err = api.importPlace(ctx, api.store.DB(), person, wanted.Source, wanted.ParentID, wanted.FolderID, wanted.NewFolder)
		if errors.As(err, &refusal) || errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, errAppManages) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
	}
	return []string{cmp.Or(folder, parent)}, nil
}

// keptOutside are the people from outside who are told of a request for access
// to an item, and what it says, as its owner or its drive's managers.
func (api *API) keptOutside(ctx context.Context, id string) ([]account.OutsidePlace, error) {
	item, err := loadFile(ctx, api.store.DB(), member{}, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	people, err := api.keepers(ctx, api.store.DB(), item)
	if err != nil {
		return nil, err
	}
	places := []account.OutsidePlace{}
	for _, one := range people {
		if out, err := api.isOutside(ctx, one); err != nil {
			return nil, err
		} else if out {
			places = append(places, account.OutsidePlace{ID: one, Name: cmp.Or(api.addressOf(ctx, one), one)})
		}
	}
	return places, nil
}

// writtenItems are the items a request writes in: the file its route names,
// or the folders what it makes goes in.
func writtenItems(request *http.Request) ([]string, error) {
	rest, found := "", false
	for _, root := range []string{Root, UploadRoot, UploadAlias} {
		if rest, found = strings.CutPrefix(request.URL.Path, root); found {
			break
		}
	}
	// A shared drive's name, which whoever is in it reads.
	for _, drives := range []string{"drives/", "teamdrives/"} {
		if id, named := strings.CutPrefix(rest, drives); found && named && request.Method == http.MethodPatch {
			return []string{id}, nil
		}
	}
	if !found || rest != "files" && !strings.HasPrefix(rest, "files/") {
		return nil, nil
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(rest, "files"), "/"), "/")
	named := strings.FieldsFunc(request.URL.Query().Get("addParents"), func(r rune) bool { return r == ',' || r == ' ' })
	made := parts[0] == "" || len(parts) == 2 && parts[1] == "copy"
	if !made {
		if parts[0] == "generateIds" || parts[0] == "trash" || len(parts) > 1 && slices.Contains(quietOnFile, parts[1]) {
			return nil, nil
		}
		return append(named, parts[0]), nil
	}
	given := struct {
		Parents []string `json:"parents"`
	}{}
	body, err := io.ReadAll(metadataPart(request))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) > 0 && json.Unmarshal(body, &given) != nil {
		// What doesn't read is the handler's to refuse.
		return nil, nil
	}
	if named = append(named, given.Parents...); len(named) == 0 && parts[0] != "" {
		// A copy told no folder goes beside what it is of.
		return parts[:1], nil
	}
	return named, nil
}

// metadataPart is what a request says of what it makes: its body, or the
// first part of one that holds the content too; nothing for content alone.
func metadataPart(request *http.Request) io.Reader {
	kind, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	switch {
	case request.Body == nil:
		return strings.NewReader("")
	case err == nil && strings.HasPrefix(kind, "multipart/"):
		first, err := multipart.NewReader(request.Body, params["boundary"]).NextPart()
		if err != nil {
			return strings.NewReader("")
		}
		return first
	case request.URL.Query().Get("uploadType") == "media":
		return strings.NewReader("")
	}
	return request.Body
}
