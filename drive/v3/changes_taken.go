package v3

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// Who a change takes an item, or a shared drive, from hears of it as removed,
// so their open screens empty within seconds of it: the change log keeps with a
// permission taken off an item whom it reached, and a shared drive deleted
// keeps its members till it goes for good. Only that something changed is told
// (screens_tell.go); the item's name never is.

// takenFrom is whom a permission reached, as the change log keeps it: a
// person, a group or a domain and its key, a group's with when it was given it,
// as who left the group before then never had it, a link as one (linkLetIn);
// "" for one that reached no one yet (an address not yet anyone's).
func takenFrom(perm permission) string {
	switch {
	case perm.kind == "user" && perm.userID != "":
		return "user:" + perm.userID
	case perm.kind == "group" && perm.groupID != "":
		return "group:" + perm.groupID + takenSince + perm.since
	case perm.kind == "domain" && perm.domain != "":
		return takenFromDomain + perm.domain
	case perm.kind == "anyone":
		return takenFromAnyone
	}
	return ""
}

// takenSince stands between a group and when it was given what is taken off it.
const takenSince = "@"

// wasGiven says whether a permission taken off an item, as takenFrom keeps
// it, was given to the person: theirs, or a group's of theirs, one they left
// since it was given too. A link gives an item to nobody (linkLetIn).
func (api *API) wasGiven(ctx context.Context, person member, taken string) bool {
	kind, key, ok := strings.Cut(taken, ":")
	if !ok || key == "" {
		return false
	}
	switch kind {
	case "user":
		return key == person.UserID
	case "group":
		key, since, _ := strings.Cut(key, takenSince)
		var keys []string
		listed, err := api.groupsOf(ctx, api.store.DB(), person)
		if err != nil || json.Unmarshal([]byte(listed), &keys) != nil {
			return false
		}
		if slices.Contains(keys, key) {
			return true
		}
		left, err := api.leftGroup(ctx, person, key, since)
		return err == nil && left
	}
	return false
}

// wasMember says whether the person was a member of a shared drive since
// deleted, whose members it keeps till it goes for good.
func (api *API) wasMember(ctx context.Context, q querier, person member, driveID string) (bool, error) {
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return false, err
	}
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return false, err
	}
	var was bool
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drives d JOIN permissions p ON p.drive_id = d.id
		WHERE d.id = ? AND d.deleted_time IS NOT NULL AND (`+theirs+` OR `+toDomains+`))`, driveID, person.UserID, groups, domains).Scan(&was)
	return was, err
}
