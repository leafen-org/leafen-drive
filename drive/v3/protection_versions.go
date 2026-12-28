package v3

import (
	"context"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
)

// A file's earlier versions keep what a data protection rule found in it after
// its newest no longer holds it. So that a rule was once met is kept as long as
// the file is: its finding stays once nothing is found, with no time (a finding
// of now has the time it began), and while any rule keeps files from people
// outside the organization, those of them who edit such a file have its
// current version alone. Its owner and the organization's people read them all.

// letFindingGo lets go of what a rule found: all of it of one that never held
// for the file, and of one that did all but that it did.
const (
	dropFinding   = `DELETE FROM protection_findings WHERE told = 0`
	letsFindingGo = `UPDATE protection_findings SET found = '[]', holds = 0, time = '' WHERE told = 1 AND time <> ''`
)

// onceMet says whether a data protection rule with an action, "" any, held
// for a file once, by what is kept of it and the rules' log, which has it of
// before findings were kept and of a file that was deleted and brought back.
func onceMet(ctx context.Context, q querier, item *file, action string) (bool, error) {
	var met bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM protection_findings g JOIN protection_rules r ON r.id = g.rule_id
			WHERE g.file_id = ?1 AND g.told = 1 AND (?2 = '' OR json_extract(r.action, '$.type') = ?2))
		OR EXISTS (SELECT 1 FROM log_events INDEXED BY log_events_file WHERE file_id = ?1 AND event = '`+eventMatched+`' AND log = '`+logOfRules+`'
			AND (?2 = '' OR json_extract(detail, '$.triggered_action') = ?2))`, item.ID, action).Scan(&met)
	return met, err
}

// anyRule says whether a rule with an action is on: with actionBlock, whether
// one keeps files from people outside the organization.
func (api *API) anyRule(ctx context.Context, action string) (bool, error) {
	rules, _, err := api.protections(ctx)
	return slices.ContainsFunc(rules, func(rule *protectionRule) bool { return rule.State == ruleActive && rule.Action.Type == action }), err
}

// earlierKept says whether the versions of a file before its current one are
// kept from the person in their role on it.
func (known *roles) earlierKept(ctx context.Context, item *file, role string) (bool, error) {
	if role == "owner" || known.person.domainAdmin {
		return false, nil
	}
	if known.apart == nil {
		apart, err := known.api.isOutside(ctx, known.person.UserID)
		if err == nil && apart {
			apart, err = known.api.anyRule(ctx, actionBlock)
		}
		if err != nil {
			return false, err
		}
		known.apart = &apart
	}
	if !*known.apart {
		return false, nil
	}
	return onceMet(ctx, known.q, item, "")
}

// everyVersion names no version, but all of a file's.
const everyVersion = "*"

// versionKept is earlierKept of one version, "" and "head" the current.
func (api *API) versionKept(ctx context.Context, q querier, person member, item *file, role, revision string) (bool, error) {
	if revision == "" || revision == "head" || revision == item.HeadRevision.String {
		return false, nil
	}
	return api.rolesOf(q, person).earlierKept(ctx, item, role)
}

// refusedVersion answers a request for a version that is kept from whoever
// asks, as the request of one who may read none.
func (api *API) refusedVersion(response http.ResponseWriter, request *http.Request, q querier, person member, item *file, role, revision string) bool {
	kept, err := api.versionKept(request.Context(), q, person, item, role, revision)
	if err != nil {
		writeBackendError(response, err)
	} else if kept {
		writeForbidden(response, "insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	return err != nil || kept
}

// publishedKept says whether what is published of a file is kept from whoever
// reads it: a version before its current one, of a file a rule held for once
// while such a rule is on. One that keeps people from taking its files keeps
// it from everyone, the organization's people too (inside), as what is
// published is a copy; one that keeps files from people outside, from them
// alone.
func (api *API) publishedKept(ctx context.Context, q querier, item *file, revision string) (kept, inside bool, err error) {
	if revision == item.HeadRevision.String {
		return false, false, nil
	}
	for _, action := range []string{actionNoCopy, actionBlock} {
		kept, err := api.anyRule(ctx, action)
		if err == nil && kept {
			kept, err = onceMet(ctx, q, item, action)
		}
		if err != nil || kept {
			return kept, action == actionNoCopy, err
		}
	}
	return false, false, nil
}

// readFromOutside says whether whoever a request is of isn't known to be of
// the organization.
func (api *API) readFromOutside(request *http.Request) (bool, error) {
	identity, signedIn := account.FromRequest(request)
	if !signedIn {
		return true, nil
	}
	return api.isOutside(request.Context(), identity.UserID)
}
