package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What an administrator is asked before their agent changes what the
// organization goes by (agent_asks.go): the change by its name, what it is
// of, and what it sends, a line for each value.

// organizationAsk is a route of the organization's as a question says it.
type organizationAsk struct {
	// word is what the route does (organizationWords), and named the query that
	// reads what the thing it names is called, by its ID; what the directory
	// keeps is named by it (organizationNamed).
	word, named string
	// final is a route that can't be undone, or finalWhen one that can't by
	// what it sends: its person proves it is them each time
	// (console_final.go), and an agent's is asked each time on any
	// connection.
	final     bool
	finalWhen func(sent sentBody) bool
}

// trustTurnedOff is turning the trust rules off, which deletes every one:
// with enabled false, or not sent.
func trustTurnedOff(sent sentBody) bool {
	enabled, _ := sent.value("enabled").(bool)
	return !enabled
}

// organizationAsks are the organization's routes that ask, with the words
// each is asked about in; any other change of its is org.changes.
var organizationAsks = func() map[string]organizationAsk {
	const (
		directory, leafen                       = "/drive/admin/directory/v1/", "/drive/admin/leafen/v1/"
		rule, detector, trust, matter, hold     = `protection_rules`, `protection_detectors`, `trust_rules`, `vault_matters`, `vault_holds`
		editor, units                           = `outside_editors`, directory + "customer/{customer}/orgunits/{path...}"
		rules, detectors, retention, trustRules = ProtectionRoot + "rules", ProtectionRoot + "detectors", RetentionRoot + "rules", TrustRoot + "rules"
	)
	const reportedName = `SELECT title FROM spam_reports WHERE id = ?`
	const templateName = `SELECT f.name FROM default_templates t JOIN files f ON f.id = t.file_id WHERE t.id = ?`
	byName := func(table string) string { return `SELECT name FROM ` + table + ` WHERE id = ?` }
	return map[string]organizationAsk{
		"/drive/admin/": {word: "org.changes"}, "/drive/v1/": {word: "org.changes"},
		"PATCH " + directory + "users/{id}": {word: "org.movesUser"}, "PUT " + directory + "users/{id}": {word: "org.movesUser"},
		"DELETE " + units: {word: "org.deletesUnit", final: true}, "PATCH " + directory + "customers/{id}": {word: "org.renames"},
		"PUT " + directory + "customers/{id}": {word: "org.renames"},
		"POST /drive/v1/policies":             {word: "org.sets"}, "DELETE /drive/v1/policies/{id}": {word: "org.resets"},
		"PUT " + leafen + "groupPriorities": {word: "org.ordersGroups"}, "PUT " + leafen + "allowlistedDomains": {word: "org.setsDomains"},
		"POST " + leafen + "customDirectories": {word: "org.savesDirectory"}, "PUT " + leafen + "customDirectories/{id}": {word: "org.savesDirectory"},
		"DELETE " + leafen + "customDirectories/{id}": {word: "org.deletesDirectory", final: true},
		"POST " + leafen + "targetAudiences":          {word: "org.savesAudience"}, "PUT " + leafen + "targetAudiences/{id}": {word: "org.savesAudience"},
		"DELETE " + leafen + "targetAudiences/{id}":                     {word: "org.deletesAudience", final: true},
		transfersInsertHTTPMethod + " " + transfersInsertPath:           {word: "org.transfers"},
		"POST /drive/v1/orgUnits/{unit}/memberships/{id}":               {word: "org.movesDrive"},
		"POST " + Root + "outsideEditors":                               {word: "org.savesEditor"},
		"PATCH " + Root + "outsideEditors/{id}":                         {word: "org.savesEditor", named: byName(editor)},
		"POST " + Root + "defaultTemplates":                             {word: "org.setsTemplate"},
		"POST " + Root + "defaultTemplates/{id}/sync":                   {word: "org.syncsTemplate", named: templateName},
		"DELETE " + LabelsRoot + "labels/{id}":                          {word: "org.deletesLabel", named: labelTitle, final: true},
		"POST " + LabelsRoot + "labels/{id}/permissions":                {word: "org.labelUsers", named: labelTitle},
		"DELETE " + LabelsRoot + "labels/{id}/permissions/{permission}": {word: "org.endsLabelUse"},
		"POST " + rules:                                         {word: "org.savesRule"},
		"PUT " + rules + "/{id}":                                {word: "org.savesRule", named: byName(rule)},
		"DELETE " + rules + "/{id}":                             {word: "org.deletesRule", named: byName(rule), final: true},
		"POST " + detectors:                                     {word: "org.savesDetector"},
		"PUT " + detectors + "/{id}":                            {word: "org.savesDetector", named: byName(detector)},
		"DELETE " + detectors + "/{id}":                         {word: "org.deletesDetector", named: byName(detector), final: true},
		"PUT " + TrustRoot + "state":                            {word: "org.turnsTrust", finalWhen: trustTurnedOff},
		"POST " + trustRules:                                    {word: "org.savesTrust"},
		"PUT " + trustRules + "/{id}":                           {word: "org.savesTrust", named: byName(trust)},
		"DELETE " + trustRules + "/{id}":                        {word: "org.deletesTrust", named: byName(trust), final: true},
		"POST " + retention:                                     {word: "org.savesRetention"},
		"PUT " + retention + "/{id}":                            {word: "org.savesRetention"},
		"PATCH " + RetentionRoot + "settings":                   {word: "org.setsRetention"},
		"DELETE " + retention + "/{id}":                         {word: "org.deletesRetention", final: true},
		"POST " + VaultRoot + "matters/{id}":                    {word: "org.turnsMatter", named: byName(matter)},
		"DELETE " + VaultRoot + "matters/{id}":                  {word: "org.deletesMatter", named: byName(matter)},
		"POST " + VaultRoot + "matters/{matter}/holds":          {word: "org.savesHold"},
		"PUT " + VaultRoot + "matters/{matter}/holds/{id}":      {word: "org.savesHold", named: byName(hold)},
		"DELETE " + VaultRoot + "matters/{matter}/holds/{id}":   {word: "org.deletesHold", named: byName(hold), final: true},
		"POST " + VaultRoot + "matters/{id}/exports":            {word: "org.exports", named: byName(matter)},
		"DELETE " + VaultRoot + "matters/{matter}/exports/{id}": {word: "org.deletesExport", named: byName(`vault_exports`), final: true},
		"POST " + VaultRoot + "matters/{id}/files/{file}/link":  {word: "org.downloadsFound"},
		"DELETE " + leafen + "reports/{id}":                     {word: "org.deletesReport", named: reportedName},
		storageEraseHTTPMethod + " " + storageErasePath:         {word: "org.erasesDeleted", final: true},
		"POST " + ImportPath + "imports/{id}/shares":            {word: "sharesImport"},
		"POST " + MigrationsPath + "/{id}/shares":               {word: "sharesMigration"},
	}
}()

// organizationRoute says whether a route is an administrator's alone.
func organizationRoute(path string) bool {
	return !strings.HasPrefix(path, ImportPath+"imports/")
}

// of words the question for a change an administrator's agent makes, nothing
// where the person doesn't run the organization: the route refuses them.
func (ask organizationAsk) of(asking *asking, request *http.Request) error {
	ctx := request.Context()
	if organizationRoute(request.URL.Path) {
		if runs, err := asking.api.administers(ctx, asking.person.UserID); err != nil {
			return err
		} else if !runs {
			return account.ErrAppUnasked
		}
	}
	sent, err := peekSent(request)
	if err != nil {
		return unjudged(err)
	}
	id := request.PathValue("id") + request.PathValue("path")
	switch ask.word {
	case "org.movesUser":
		// Whether others find them opens nothing of theirs.
		if sent.value("orgUnitPath") == nil {
			return account.ErrAppUnasked
		}
		id = asking.api.addressOf(ctx, id)
	case "sharesImport":
		one, err := asking.api.importOf(ctx, asking.api.store.DB(), asking.person, id)
		if err != nil {
			return err
		}
		if one.state != "done" {
			return account.ErrAppUnasked
		}
		wanted, err := body[importSharesWantedWire](request)
		if err != nil {
			return unjudged(err)
		}
		asking.title(asking.organization(ask.word), one.folderName.String)
		return asking.opensAgain(ctx, wanted.People, migrationSettings{}, wanted)
	case "sharesMigration":
		one, err := scanMigration(asking.api.store.DB().QueryRowContext(ctx, migrationSelect+` WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		wanted, err := body[importSharesWantedWire](request)
		if err != nil {
			return unjudged(err)
		}
		asking.title(asking.organization(ask.word), one.name)
		return asking.opensAgain(ctx, one.people, one.settings, wanted)
	case "org.transfers":
		old, _ := sent.value("oldOwnerUserId").(string)
		next, _ := sent.value("newOwnerUserId").(string)
		receiver, err := asking.api.receiver(ctx, old, next)
		if err != nil {
			return err
		}
		asking.title(asking.organization(ask.word), "")
		asking.more(meant.Plain(asking.api.addressOf(ctx, old) + " → " + receiver.Email))
		return nil
	case "org.endsLabelUse":
		return asking.endsLabelUse(ctx, id, request.PathValue("permission"))
	case "org.downloadsFound":
		return asking.downloadsFound(ctx, id, request.PathValue("file"))
	case "org.deletesRetention":
		return asking.deletesRetention(ctx, id)
	case "org.savesRetention":
		return asking.savesRetention(ctx, sent, id)
	case "org.setsRetention":
		return asking.setsRetention(ctx, sent)
	case "org.movesDrive":
		_, drive, _ := strings.Cut(strings.TrimSuffix(id, ":move"), ";")
		to, _ := sent.value("destinationOrgUnit").(string)
		unit := strings.TrimPrefix(to, "orgUnits/")
		if err := asking.api.movableToUnit(ctx, asking.person, drive, unit); err != nil {
			return err
		}
		asking.title(asking.organization(ask.word), asking.api.driveName(ctx, drive))
		asking.more(meant.Only(meant.Name(asking.api.unitPath(ctx, unit))))
		return nil
	case "org.sets":
		// One there are no words of is said as it is sent, below.
		if said, err := asking.setsPolicy(ctx, sent); said || err != nil {
			return err
		}
	case "org.erasesDeleted":
		asking.question.Final, asking.question.Always = true, true
		return asking.erasesDeleted(ctx, sent)
	case "org.turnsMatter":
		before, action, _ := strings.Cut(id, ":")
		id = before
		sent["action"] = action
	}
	if ask.named != "" && id != "" {
		name := ""
		err := asking.api.store.DB().QueryRowContext(ctx, ask.named, id).Scan(&name)
		if ask.final && errors.Is(err, sql.ErrNoRows) {
			return errNotFound // what can't be undone doesn't go on unasked either (ConsoleLets)
		} else if err == nil && name != "" {
			id = name
		}
	} else if id != "" {
		id = asking.api.organizationNamed(ctx, asking.person.UserID, ask.word, id, asking.language)
	}
	asking.title(asking.organization(ask.word), id)
	final := ask.final || ask.finalWhen != nil && ask.finalWhen(sent)
	asking.question.Final, asking.question.Always = final, final
	if ask.word == "org.setsDomains" {
		return asking.setsDomains(ctx, sent)
	}
	called := func(at string) string { return sentCalled(ask.word, at, asking.language) }
	for _, line := range sentLines(sent, called, func(at, value string) string {
		if words, known := sentWords[ask.word][at].of[value]; known {
			return words.in(asking.language)
		}
		return asking.api.sentNamed(ctx, at, value, asking.language)
	}, asking.language) {
		asking.more(meant.Plain(line))
	}
	return nil
}

// sentMost is how many lines of what a request sends a question says.
const sentMost = 20

// sentLines are what a request sends, a line for each value, called by where
// it is (called): what has no words of its own is said as it is sent (said).
func sentLines(sent sentBody, called func(at string) string, said func(at, value string) string, language string) []string {
	var lines []string
	var walk func(at string, value any)
	walk = func(at string, value any) {
		switch value := value.(type) {
		case map[string]any:
			for _, key := range slices.Sorted(maps.Keys(value)) {
				walk(strings.TrimPrefix(at+"."+key, "."), value[key])
			}
		case []any:
			simple := make([]string, 0, len(value))
			for _, each := range value {
				if _, held := each.(map[string]any); held {
					for n, each := range value {
						walk(fmt.Sprintf("%s[%d]", at, n+1), each)
					}
					return
				}
				simple = append(simple, meant.OneLine(said(at, fmt.Sprint(each)), 120))
			}
			lines = append(lines, meant.Rows(called(at), simple, language)...)
		case nil:
		default:
			lines = append(lines, called(at)+": "+meant.OneLine(said(at, fmt.Sprint(value)), 120))
		}
	}
	walk("", map[string]any(sent))
	if len(lines) > sentMost {
		lines = append(lines[:sentMost], "…")
	}
	return lines
}

// movesByUpload asks of a move made along with new content.
func (asking *asking) movesByUpload(request *http.Request) error {
	request = request.Clone(context.WithoutCancel(request.Context()))
	request.Body = http.NoBody
	return asking.opens(request)
}
