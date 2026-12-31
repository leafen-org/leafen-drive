package v3

import (
	"context"

	"leafen.org/leafen/internal/directory/conditions"
)

// The parts of the drive's log's events, and of its rules' (log_read.go), an
// administrator may ask for: by a request's own parameters, and by conditions
// joined by and or by or, which every log of the console reads alike
// (internal/directory/conditions). A part is turned into SQL here alone.

// logField is a part of an event that may be asked for.
type logField struct {
	column string
	// named is a part an event in a place of an app passed on is told without
	// (withoutNames): what isn't told isn't found by either.
	named bool
	asked conditions.Asked
	// filter is a part filters takes too, one of the log's parameters.
	filter bool
}

// logFields are the parts, by the names the log tells them by, and those of an
// event that aren't its parameters.
var logFields = map[string]logField{
	"doc_id":          {column: "file_id", filter: true},
	fieldTitle:        {column: "title", named: true, asked: conditions.Partly},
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
	"time":            {column: "time", asked: conditions.Timed},
}

// The fields whose values are read before they are asked for.
const (
	fieldTitle   = "doc_title"
	fieldActor   = "actor"
	fieldAddress = "ip_address"
)

// logAsked is how each part may be asked for in conditions.
var logAsked = func() map[string]conditions.Asked {
	asked := map[string]conditions.Asked{}
	for name, field := range logFields {
		asked[name] = field.asked
	}
	return asked
}()

// logAsking reads what a request asks of a log.
type logAsking struct {
	api    *API
	person member
	// without are the places whose files' names aren't told to whoever asks.
	without []handedPlace
}

// tree is a request's conditions as SQL with its values.
func (asking *logAsking) tree(ctx context.Context, given string) (string, []any, error) {
	asked, err := conditions.Read(given, logAsked)
	if err != nil {
		return "", nil, invalid(err.Error())
	}
	return asked.SQL(func(test conditions.Test) (string, []any, error) { return asking.met(ctx, test) })
}

// met is that a part is, isn't or has a value, as SQL with what it binds. A
// part of an event that isn't told is found neither by what it is nor by what
// it isn't.
func (asking *logAsking) met(ctx context.Context, test conditions.Test) (string, []any, error) {
	field := logFields[test.Field]
	switch test.Field {
	case fieldAddress:
		address, err := asking.api.directory.AddressAsked(asking.person.Identity, test.Value)
		if err != nil {
			return "", nil, forbidden("forbidden", "The addresses in the log are told to an administrator logged in, not to a key of theirs.")
		}
		test.Value = address
	case fieldActor:
		who, err := asking.api.logUser(ctx, test.Value)
		if err != nil {
			return "", nil, err
		}
		// Whom no one is: what the server did by itself, which is no one's, isn't theirs.
		if who == "" {
			return map[bool]string{true: "FALSE", false: "TRUE"}[test.Operator == conditions.Is], nil, nil
		}
		test.Value = who
	}
	condition, value := test.Of(field.column)
	if field.named && len(asking.without) > 0 {
		return "(drive_id NOT IN (SELECT value FROM json_each(?)) AND " + condition + ")", []any{handedDrives(asking.without), value}, nil
	}
	return condition, []any{value}, nil
}
