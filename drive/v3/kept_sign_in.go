package v3

import (
	"context"
	"encoding/json"

	"leafen.org/leafen/internal/account"
)

// keptSignIn is which of a person's sign-ins something kept for them was made
// in — a channel, an editor's token —, of an account.Identity: the server is
// asked whether it still signs its person in (Checks.SessionAlive).
type keptSignIn struct {
	Session    string `json:"session,omitempty"`
	Connection string `json:"connection,omitempty"`
	Password   string `json:"password,omitempty"`
}

// signInOf is the sign-in a person's request came with, as it is kept.
func signInOf(person member) string {
	written, _ := json.Marshal(keptSignIn{Session: person.SessionID, Connection: person.ConnectionID, Password: person.PasswordID})
	return string(written)
}

// signedInByBrowser says whether a sign-in kept is a browser's session, not an
// app's or an agent's connection or a password for one app.
func signedInByBrowser(kept string) bool {
	var one keptSignIn
	return json.Unmarshal([]byte(kept), &one) == nil && one.Session != ""
}

// signInAlive says whether a sign-in kept still signs its person in; a
// connection's key, while it may still do what is kept for it does (grade).
func (api *API) signInAlive(ctx context.Context, userID, kept string, grade account.Grade) (bool, error) {
	if api.checks.SessionAlive == nil {
		return true, nil
	}
	person := signedInAs(userID, kept)
	if person.SessionID == "" && person.ConnectionID == "" && person.PasswordID == "" {
		return false, nil
	}
	if person.ConnectionID != "" {
		person.Grade = grade
	}
	return api.checks.SessionAlive(ctx, person)
}

// signedInAs is a person as a sign-in kept has them, with none where it
// doesn't read.
func signedInAs(userID, kept string) account.Identity {
	var one keptSignIn
	_ = json.Unmarshal([]byte(kept), &one)
	return account.Identity{UserID: userID, SessionID: one.Session, ConnectionID: one.Connection, PasswordID: one.Password}
}
