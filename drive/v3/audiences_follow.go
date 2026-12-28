package v3

import (
	"context"
	"slices"
	"strings"

	"leafen.org/leafen/internal/directory"
)

// Following who is in a target audience something is shared with, beside the
// company's groups (groups_follow.go) and as one of them: it goes by the
// domain a permission names it by, and in it are the people an administrator
// put in it and those of its groups, whoever they came or left by. So one put
// in it or taken out, a group put in it or taken out, and the audience deleted
// are told as one who comes into a group or leaves it is, and one in it twice
// hears nothing of one of them.

// audienceDomains ends every target audience's domain (TargetAudience.Domain).
var audienceDomains = directory.TargetAudience{}.Domain("")

// audiencesNamed are the target audiences a permission names, the
// organization's own left out: those there are, and, with nobody in it, one
// deleted since it was followed.
func (api *API) audiencesNamed(ctx context.Context, q querier, followed []string) ([]directory.TargetAudience, error) {
	all, err := api.directory.Audiences(ctx)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(slices.Clone(all), func(audience directory.TargetAudience) bool { return audience.ID == directory.Everyone })
	for _, group := range followed {
		id, one := strings.CutSuffix(group, audienceDomains)
		if one && !slices.ContainsFunc(all, func(audience directory.TargetAudience) bool { return audience.ID == id }) {
			all = append(all, directory.TargetAudience{ID: id})
		}
	}
	named := []directory.TargetAudience{}
	for _, audience := range all {
		var shared bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions WHERE type = 'domain' AND domain = ?)`, audience.Domain("")).Scan(&shared); err != nil {
			return nil, err
		}
		if shared {
			named = append(named, audience)
		}
	}
	return named, nil
}

// followAudiences takes up who came into the target audiences and who left
// them, once their groups are, and says whether anyone did.
func (api *API) followAudiences(ctx context.Context, audiences []directory.TargetAudience, followed []string) (bool, error) {
	db, told := api.store.DB(), false
	for _, audience := range audiences {
		domain := audience.Domain("")
		people, err := idsOf(ctx, db, `SELECT value FROM json_each(?) UNION SELECT user_id FROM group_people WHERE group_id IN (SELECT value FROM json_each(?))`,
			listed(audience.Users), listed(audience.Groups))
		if err != nil {
			return told, err
		}
		// The share told those in it as it was made.
		if !slices.Contains(followed, domain) {
			if err := api.beginWith(ctx, domain, people); err != nil {
				return told, err
			}
			continue
		}
		known, err := idsOf(ctx, db, `SELECT user_id FROM group_people WHERE group_id = ?`, domain)
		if err != nil {
			return told, err
		}
		came, left := without(people, known), without(known, people)
		if err := api.keepMoved(ctx, domain, came, left, true); err != nil {
			return told, err
		}
		told = told || len(came)+len(left) > 0
	}
	return told, nil
}

// without are the IDs of one list that aren't in another.
func without(ids, others []string) []string {
	there := make(map[string]bool, len(others))
	for _, id := range others {
		there[id] = true
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return there[id] })
}
