package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// What an administrator asks the logs for beyond parameters that must all be
// met: conditions joined by and or by or, and groups of them inside one
// another (contracts/drive-log-wire.json, LogConditions), which conditions
// takes as JSON. A condition is turned into SQL here alone: its field and its
// operator pick a text of this file, and its value is always bound.

const (
	// conditionLevels is how far groups go inside one another, the outermost
	// counted; conditionsMost how many conditions there are in all, and
	// conditionLongest how many characters one's value has.
	conditionLevels  = 3
	conditionsMost   = 50
	conditionLongest = 1000
)

// logField is a part of an event that may be asked for.
type logField struct {
	column string
	// named is a part an event in a place of an app passed on is told without
	// (withoutNames): what isn't told isn't found by either.
	named bool
	// words is a part that may be asked for by some of its text.
	words bool
	// filter is a part filters takes too, one of the log's parameters.
	filter bool
}

// logFields are the parts, by the names the log tells them by, and those of an
// event that aren't its parameters.
var logFields = map[string]logField{
	"doc_id":          {column: "file_id", filter: true},
	fieldTitle:        {column: "title", named: true, words: true},
	"owner":           {column: "owner", filter: true},
	"new_owner":       {column: "COALESCE(detail ->> '$.new_owner', '')", named: true, filter: true},
	"target_user":     {column: "COALESCE(detail ->> '$.target_user', '')", named: true, filter: true},
	"visibility":      {column: "visibility", filter: true},
	"old_visibility":  {column: "old_visibility", filter: true},
	"shared_drive_id": {column: "drive_id", filter: true},
	"rule_id":         {column: "COALESCE(detail ->> '$.rule_id', '')", filter: true},
	"severity":        {column: "COALESCE(detail ->> '$.severity', '')", filter: true},
	"event_name":      {column: "event"},
	"caller":          {column: "caller"},
	fieldActor:        {column: "actor_id"},
	fieldAddress:      {column: "ip_address"},
	fieldTime:         {column: "time"},
}

// The fields whose values are read before they are asked for.
const (
	fieldTitle   = "doc_title"
	fieldActor   = "actor"
	fieldAddress = "ip_address"
	fieldTime    = "time"
)

// logOperators are how a part is asked for, by the names a condition has.
var logOperators = map[string]string{
	"is": "%s = ?", "is_not": "%s <> ?", "contains": `%s LIKE ? ESCAPE '\'`, "not_contains": `%s NOT LIKE ? ESCAPE '\'`,
	"after": "%s >= ?", "before": "%s <= ?",
}

// logAsking reads what a request asks of a log.
type logAsking struct {
	api    *API
	person member
	// without are the places whose files' names aren't told to whoever asks.
	without []handedPlace
	// left is how many more conditions a tree may have.
	left int
}

// tree is a request's conditions as SQL with its values.
func (asking *logAsking) tree(ctx context.Context, given string) (string, []any, error) {
	var conditions logConditionsWire
	reading := json.NewDecoder(strings.NewReader(given))
	reading.DisallowUnknownFields()
	if err := reading.Decode(&conditions); err != nil || reading.More() {
		return "", nil, invalid(`Invalid value for conditions: it takes {"op": "or", "of": [{"test": {"field": "visibility", "operator": "is", "value": "people_with_link"}}]}.`)
	}
	asking.left = conditionsMost
	return asking.group(ctx, conditions, 1)
}

func (asking *logAsking) group(ctx context.Context, conditions logConditionsWire, level int) (string, []any, error) {
	if test := conditions.Test; test != nil {
		if conditions.Op != "" || conditions.Of != nil {
			return "", nil, invalid("Invalid value for conditions: each is a test, or an op with of.")
		}
		if asking.left--; asking.left < 0 {
			return "", nil, invalid(fmt.Sprintf("Invalid value for conditions: at most %d of them.", conditionsMost))
		}
		return asking.test(ctx, test.Field, test.Operator, test.Value)
	}
	join, known := map[string]string{"and": " AND ", "or": " OR "}[conditions.Op]
	switch {
	case !known:
		return "", nil, invalid("Invalid value for conditions: a group's op is and or or.")
	case len(conditions.Of) == 0:
		return "", nil, invalid("Invalid value for conditions: a group has a condition at least.")
	case level > conditionLevels:
		return "", nil, invalid(fmt.Sprintf("Invalid value for conditions: groups go at most %d levels inside one another.", conditionLevels))
	}
	parts, values := make([]string, 0, len(conditions.Of)), []any{}
	for _, each := range conditions.Of {
		next := level
		if each.Test == nil {
			next++
		}
		part, bound, err := asking.group(ctx, each, next)
		if err != nil {
			return "", nil, err
		}
		parts, values = append(parts, part), append(values, bound...)
	}
	return "(" + strings.Join(parts, join) + ")", values, nil
}

// test is one condition as SQL with its values.
func (asking *logAsking) test(ctx context.Context, name, operator, value string) (string, []any, error) {
	field, known := logFields[name]
	if !known {
		return "", nil, invalid("Invalid value for conditions: there is no field " + shortened(name) + ".")
	}
	timed, partly := operator == "after" || operator == "before", operator == "contains" || operator == "not_contains"
	if logOperators[operator] == "" || timed != (name == fieldTime) || partly && !field.words {
		return "", nil, invalid("Invalid value for conditions: " + name + " can't be asked for by " + shortened(operator) + ".")
	}
	if value == "" || utf8.RuneCountInString(value) > conditionLongest {
		return "", nil, invalid(fmt.Sprintf("Invalid value for conditions: %s takes a value of at most %d characters.", name, conditionLongest))
	}
	if name == fieldTime {
		at, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return "", nil, invalid("Invalid value for conditions: " + name + " takes an RFC 3339 time.")
		}
		value = at.UTC().Format(timeLayout)
	}
	return asking.met(ctx, name, operator, value)
}

// met is that a field is, isn't or has a value, as SQL with what it binds. A
// part of an event that isn't told is found neither by what it is nor by what
// it isn't.
func (asking *logAsking) met(ctx context.Context, name, operator, value string) (string, []any, error) {
	field := logFields[name]
	switch name {
	case fieldTitle:
		if operator == "contains" || operator == "not_contains" {
			value = "%" + likeEscape(value) + "%"
		}
	case fieldAddress:
		address, err := asking.api.directory.AddressAsked(asking.person.Identity, value)
		if err != nil {
			return "", nil, forbidden("forbidden", "The addresses in the log are told to an administrator logged in, not to a key of theirs.")
		}
		value = address
	case fieldActor:
		who, err := asking.api.logUser(ctx, value)
		if err != nil {
			return "", nil, err
		}
		// Whom no one is: what the server did by itself, which is no one's, isn't theirs.
		if who == "" {
			return map[bool]string{true: "FALSE", false: "TRUE"}[operator == "is"], nil, nil
		}
		value = who
	}
	condition := fmt.Sprintf(logOperators[operator], field.column)
	if field.named && len(asking.without) > 0 {
		return "(drive_id NOT IN (SELECT value FROM json_each(?)) AND " + condition + ")", []any{handedDrives(asking.without), value}, nil
	}
	return condition, []any{value}, nil
}

// shortened is a request's word as an answer repeats it.
func shortened(word string) string {
	if runes := []rune(word); len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	return word
}
