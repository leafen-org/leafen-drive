package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// What a person is asked before an app of theirs does what AppRule says is
// asked about, or their agent what AgentAsks says is: what it does, to what, and whom it opens something to, as the
// drive's screens say it. A change of who has access is made and undone, so
// the question names whom it reaches as the change itself would; what the
// drive would refuse is asked nothing about, for its handler to refuse.

// AppQuestion words the question for a request an app or an agent makes as a person, in
// a language of theirs, or is account.ErrAppUnasked where there is nothing
// to ask. It changes nothing.
func (api *API) AppQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	question, err := api.asked(request, language)
	if refusal(err) != nil {
		// The handler refuses it in its own words.
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	return question, err
}

// refusal is what a question found the drive refuses its request with, nil
// where it is no refusal of the request itself.
func refusal(err error) error {
	switch refused := new(apiError); {
	case errors.As(err, &refused):
		return refused
	case errors.Is(err, errNotFound):
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such thing here."}
	case errors.Is(err, errInsufficient):
		return forbidden("insufficientPermissions", "You may not change this.")
	}
	return nil
}

// asked is AppQuestion with what the drive refuses the request with, if it does.
func (api *API) asked(request *http.Request, language string) (account.AppQuestion, error) {
	identity, ok := account.FromRequest(request)
	if !ok {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	person, err := api.join(request.Context(), identity)
	if err != nil {
		return account.AppQuestion{}, err
	}
	asking := &asking{api: api, person: person, language: delivery.WrittenLanguage(language)}
	askRoutes.ServeHTTP(asking, request)
	if !asking.question.Always {
		// What is asked each time is never a kind said yes to for an hour.
		asking.question.Kind = agentRuleOf(request).kind
	}
	if asking.does.In(asking.language) != "" {
		asking.question.Say(asking.language, asking.does, asking.details, asking.effects)
	}
	return asking.question, asking.err
}

// asking is a question on its way. It takes the place of a response, which
// the router hands each route's function; none is written.
type asking struct {
	api      *API
	person   member
	language string
	question account.AppQuestion
	// does is what the question says first, and details its lines.
	does    meant.Line
	details []meant.Line
	// effects say what a yes lets happen, where the lines above don't.
	effects []meant.Line
	err     error
}

func (*asking) Header() http.Header             { return http.Header{} }
func (*asking) Write(bytes []byte) (int, error) { return len(bytes), nil }
func (*asking) WriteHeader(int)                 {}

// askRoutes are the routes asked about that have words of their own.
var askRoutes = func() *http.ServeMux {
	routes := http.NewServeMux()
	asks := map[string]func(*asking, *http.Request) error{
		"PATCH " + Root + "files/{fileId}":                                      (*asking).opens,
		"DELETE " + Root + "files/{fileId}":                                     (*asking).deletes,
		"DELETE " + Root + "files/trash":                                        (*asking).emptiesTrash,
		"DELETE " + Root + "files/{fileId}/revisions/{revisionId}":              (*asking).deletesVersion,
		"PATCH " + Root + "files/{fileId}/revisions/{revisionId}":               (*asking).publishes,
		"POST " + Root + "files/{fileId}/permissions":                           (*asking).shares,
		"PATCH " + Root + "files/{fileId}/permissions/{permissionId}":           (*asking).changesShare,
		"DELETE " + Root + "files/{fileId}/permissions/{permissionId}":          (*asking).endsShare,
		"POST " + Root + "files/{fileId}/permissions/{permissionId}/invitation": (*asking).makesInvitation,
		"POST " + Root + "files/{fileId}/accessproposals":                       plainly(meant.DriveAsksAccess, meant.DriveAsksAccessMore),
		"POST " + Root + "files/{fileId}/accessproposals/{proposalId}":          (*asking).answersAccess,
		"POST " + Root + "files/{fileId}/approvals/{approvalId}":                (*asking).answersApproval,
		"POST " + Root + "files/{fileId}/letters":                               (*asking).writes,
		"POST " + Root + "files/{fileId}/signature:request":                     (*asking).asksToSign,
		"POST " + Root + "files/{fileId}/signature:cancel":                      (*asking).cancelsSignature,
		"PATCH " + Root + "drives/{driveId}":                                    (*asking).changesDrive,
		"DELETE " + Root + "drives/{driveId}":                                   (*asking).deletesDrive,
		teamDrivesUpdateHTTPMethod + " " + teamDrivesUpdatePath:                 (*asking).changesDrive,
		teamDrivesDeleteHTTPMethod + " " + teamDrivesDeletePath:                 (*asking).deletesDrive,
		"POST " + Root + "templates":                                            plainly(meant.DriveGivesTemplate),
		"PATCH " + Root + "templates/{fileId}":                                  onFile(meant.DriveChangesTemplate),
		"DELETE " + Root + "templates/{fileId}":                                 onFile(meant.DriveEndsTemplate),
		"POST " + Root + "versions/restore":                                     (*asking).rewinds,
		TakeoutPath:                                                             plainly(meant.DriveTakesOut, meant.DriveTakesOutMore),
		"PATCH " + UploadRoot + "files/{fileId}":                                (*asking).movesByUpload,
		"PATCH " + UploadAlias + "files/{fileId}":                               (*asking).movesByUpload,
	}
	for pattern, ask := range organizationAsks {
		asks[pattern] = ask.of
	}
	for pattern, ask := range asks {
		routes.HandleFunc(pattern, func(response http.ResponseWriter, request *http.Request) {
			asking := response.(*asking)
			asking.err = ask(asking, request)
		})
	}
	return routes
}()

// title is what a question says first: what is done, and the item's name.
func (asking *asking) title(does meant.Line, name string) {
	if asking.does = does; name != "" {
		asking.does = meant.On(does, meant.Quoted(meant.Name(name)))
	}
}

// more adds a line to a question.
func (asking *asking) more(line meant.Line) { asking.details = append(asking.details, line) }

// file is the item a request is about, as the person sees it.
func (asking *asking) file(request *http.Request) (*file, string, error) {
	return asking.api.find(request.Context(), asking.api.store.DB(), asking.person, request.PathValue("fileId"), "reader")
}

// tried runs a change and undoes it.
func (asking *asking) tried(ctx context.Context, change func(q querier) error) error {
	return asking.triedIn(ctx, func(tx *sql.Tx) error { return change(tx) })
}

// triedIn is tried of a change made of several writes in a transaction.
func (asking *asking) triedIn(ctx context.Context, change func(tx *sql.Tx) error) error {
	tx, err := asking.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return change(tx)
}

// body reads what a request sends, as its handler will.
func body[T any](request *http.Request) (T, error) {
	var sent T
	if request.Body == nil {
		return sent, nil
	}
	if err := readJSON(request.Body, &sent); err != nil {
		return sent, invalid("Invalid JSON payload received.")
	}
	return sent, nil
}

// who is whom a permission is for, as a question names them, with a word on
// one outside the organization.
func (asking *asking) who(ctx context.Context, perm permission) (meant.Value, bool, error) {
	named := []permission{perm}
	if err := asking.api.nameThem(ctx, named); err != nil {
		return meant.Value{}, false, err
	}
	perm = named[0]
	switch perm.kind {
	case "anyone":
		return meant.Said(meant.DriveAnyone), false, nil
	case "domain":
		return meant.Said(meant.DriveOrganization), false, nil
	case "group":
		if perm.gone {
			// One the company let go has no name left: its ID says which it was.
			perm.name = perm.groupID
		}
		return meant.Said(meant.DriveGroup(meant.Name(perm.name))), false, nil
	}
	name := meant.Name(perm.name)
	switch {
	case perm.name == "":
		name = meant.Whole(perm.email)
	case perm.email != "":
		name = meant.Noted(name, meant.Whole(perm.email))
	}
	outside, err := asking.api.isOutside(ctx, perm.userID)
	return name, outside || perm.userID == "", err
}

var askRoles = map[string]meant.Line{"reader": meant.DriveRoleReader, "commenter": meant.DriveRoleCommenter, "writer": meant.DriveRoleWriter,
	"fileOrganizer": meant.DriveRoleFileOrganizer, "organizer": meant.DriveRoleOrganizer, "owner": meant.DriveRoleOwner}

// askRole is a role on an item by the name the window that gives it calls it
// (rolesOn, share/roles.ts): a shared drive and the folders in it keep the
// drive's own, where a writer is its contributor, and on a file of one whoever
// may do more than write is an editor as on any file.
func askRole(role string, on *file) meant.Value {
	if on.Drive.Valid && role == "writer" && on.MimeType == FolderType {
		return meant.Said(meant.DriveRoleContributor)
	}
	if on.Drive.Valid && on.MimeType != FolderType && (role == "fileOrganizer" || role == "organizer") {
		role = "writer"
	}
	if words, known := askRoles[role]; known {
		return meant.Said(words)
	}
	return meant.Name(role)
}

// onFile asks of something done with an item that a line says whole.
func onFile(does meant.Line) func(*asking, *http.Request) error {
	return func(asking *asking, request *http.Request) error {
		item, _, err := asking.file(request)
		if err == nil {
			asking.title(does, item.Name)
		}
		return err
	}
}

// plainly asks of something its lines say whole.
func plainly(does meant.Line, more ...meant.Line) func(*asking, *http.Request) error {
	return func(asking *asking, _ *http.Request) error {
		asking.title(does, "")
		asking.details = append(asking.details, more...)
		return nil
	}
}

// drive is the shared drive a request is about, where the person is in it.
func (asking *asking) drive(request *http.Request) (*driveRow, error) {
	row, err := asking.api.loadDrive(request.Context(), asking.api.store.DB(), asking.person, drivePathID(request))
	if err != nil || row.role == "" {
		return nil, refusedAs(errNotFound)
	}
	return row, nil
}

// refusedAs is what the person doesn't find, as a refusal the handler says.
func refusedAs(err error) error {
	if errors.Is(err, errNotFound) {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Not found."}
	}
	return err
}
