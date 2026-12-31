package v3

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What an agent writes goes outside where people there read it, however they
// come to: a file anyone may open, one published to the web, and one a link
// gives as it is now, in the folder it gives.
func TestWhatPeopleOutsideReadIsToldAnAgent(t *testing.T) {
	w := newLinkWorld(t)
	given := []string{}
	w.api.checks.GivenNow = func(_ context.Context, kind string, ids []string) ([]account.OutsidePlace, error) {
		if kind == bringin.KindFiles && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(given, id) }) {
			return []account.OutsidePlace{{ID: "the link", Name: "The forms", Taken: true}}, nil
		}
		return nil, nil
	}
	kit := w.folder("Kit", "")
	inside, word := w.file("plan.txt", "text/plain", "a plan", kit), w.file("form.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", wordForm(t), w.folder("Apart", ""))
	told := func(what, method, address, body string, places ...string) {
		t.Helper()
		request := httptest.NewRequest(method, address, strings.NewReader(body))
		request = request.WithContext(account.NewContext(request.Context(), linkPeople["ann"]))
		found, err := w.api.AgentSends(request)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		names := []string{}
		for _, place := range found {
			names = append(names, place.Name)
		}
		if !slices.Equal(names, places) {
			t.Errorf("%s: told of %q, not %q", what, names, places)
		}
	}
	save, name := UploadRoot+"files/"+word+"?uploadType=media", Root+"files/"+word
	told("a file no one outside opens", "PATCH", save, "words")

	// Kept as the window of it keeps it, whose address is sealed with a server's key.
	published := func(version string, outside int) {
		t.Helper()
		if _, err := w.api.store.DB().ExecContext(context.Background(), `INSERT INTO published_files
				(file_id, token, token_hash, revision_id, outside, live, published_by, published_time)
			VALUES (?, 'sealed', 'hash', ?, ?, 1, 'ann', ?)
			ON CONFLICT (file_id) DO UPDATE SET revision_id = excluded.revision_id, outside = excluded.outside`, word, version, outside, Now()); err != nil {
			t.Fatal(err)
		}
	}
	published("", 1)
	told("one published as it changes", "PATCH", save, "words", "form.docx")
	told("its name", "PATCH", name, `{"name":"told.docx"}`, "form.docx")
	published("a version", 1)
	told("one a version of which is published", "PATCH", save, "words")
	told("the name its page has", "PATCH", name, `{"name":"told.docx"}`, "form.docx")
	published("", 0)
	told("one published to the organization", "PATCH", save, "words")

	told("a file in a folder", "PATCH", UploadRoot+"files/"+inside+"?uploadType=media", "words")
	given = []string{kit}
	told("one in a folder a link gives as it is", "PATCH", UploadRoot+"files/"+inside+"?uploadType=media", "words", "The forms")
	told("a file made there", "POST", Root+"files", `{"name":"told.txt","parents":["`+kit+`"]}`, "The forms")
}
