package v3

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// innerWord is a name or a value a request has for a thing and no person reads.
var innerWord = regexp.MustCompile(`[a-z]+[A-Z][A-Za-z]+|[A-Z]+_[A-Z_]+|[a-z]+_[a-z_]+|\btrue\b|\bfalse\b|\{org\}|: *(?:→|$)|→ *$`)

// TestEverySettingIsAskedInWords: an administrator's agent asks about each of
// the settings, every value it may have tried, by the words of the console's
// page. A setting that comes to be without its words fails here.
func TestEverySettingIsAskedInWords(t *testing.T) {
	w := newHistoryWorld(t)
	ctx := context.Background()
	w.api.checks.Administrator = func(_ context.Context, id string) (bool, error) { return id == "ann", nil }
	units, err := w.api.directory.Units(ctx)
	if err != nil {
		t.Fatal(err)
	}
	top := units.Top().ID
	ask := func(who, language, method, path, body string) (account.AppQuestion, error) {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		return w.api.AppQuestion(request.WithContext(account.NewContext(request.Context(), historyPeople[who])), language)
	}
	policy := func(settingType string, value any) string {
		body, err := json.Marshal(map[string]any{"policyQuery": map[string]any{"orgUnit": "orgUnits/" + top}, "setting": map[string]any{"type": "settings/" + settingType, "value": value}})
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	words := map[string]map[string][]string{}
	for _, setting := range Settings(w.api.directory) {
		words[setting.Type] = setting.Words
	}
	for settingType, defaults := range w.api.directory.Defaults() {
		said, known := settingWord(settingType)
		if !known {
			t.Errorf("%s has no words", settingType)
			continue
		}
		asked := map[string]settingField{}
		for _, field := range said.fields {
			asked[field.key] = field
		}
		for key, value := range defaults {
			field, known := asked[key]
			if !known {
				t.Errorf("%s of %s has no words", key, settingType)
				continue
			}
			tried := []any{value}
			if on, is := value.(bool); is {
				tried = []any{!on, on}
			}
			for word := range field.of {
				if word != "true" && word != "false" {
					tried = append(tried, word)
				}
			}
			for _, word := range words[settingType][key] {
				if _, known := field.of[word]; !known {
					t.Errorf("%s of %s has no words for %s", key, settingType, word)
				}
			}
			if field.as == "bytes" {
				tried = []any{float64(5 << 30), float64(0)}
			}
			for _, each := range tried {
				for _, language := range []string{"ko", "en"} {
					got, err := ask("ann", language, "POST", "/drive/v1/policies", policy(settingType, directory.Values{key: each}))
					lines := strings.Join(append([]string{got.Does}, got.Details...), "\n")
					if err != nil || len(got.Details) != 2 || innerWord.MatchString(strings.ReplaceAll(lines, "eSignature", "")) {
						t.Errorf("%s of %s as %v in %s: %q (%v)", key, settingType, each, language, lines, err)
					}
				}
			}
		}
	}
	for _, one := range []struct{ method, path, body, want string }{
		{"POST", "/drive/v1/policies", policy("drive_and_docs.external_sharing", directory.Values{"externalSharingMode": "DISALLOWED"}), ": On → Off"},
		// A name in another case is taken as what it is.
		{"POST", "/drive/v1/policies", strings.NewReplacer(`"setting"`, `"SETTING"`, `"type"`, `"Type"`).Replace(policy("drive_and_docs.user_storage_limit", directory.Values{"limitEnabled": true, "limitBytes": float64(5 << 30)})), "User storage limit: None → 5GB"},
		{"DELETE", "/drive/v1/policies/" + top + "~drive_and_docs.external_sharing", "", "Sharing options"},
		{"PUT", TrustRoot + "state", `{"enabled":false}`, "Trust rules: Off"},
		{"PATCH", RetentionRoot + "settings", `{"useCollaboratorsRules":true}`, "retention rules"},
		{"PUT", "/drive/admin/leafen/v1/allowlistedDomains", `{"domains":["example.test"]}`, "Domains to allow: None → example.test"},
	} {
		got, err := ask("ann", "en", one.method, one.path, one.body)
		if lines := strings.Join(append([]string{got.Does}, got.Details...), "\n"); err != nil || !strings.Contains(lines, one.want) || innerWord.MatchString(lines) {
			t.Errorf("%s %s: %q (%v), not %q", one.method, one.path, lines, err, one.want)
		}
	}
	// A setting there isn't, which its route refuses, is asked about as it is sent; a change is never let by unasked.
	if got, err := ask("ann", "en", "POST", "/drive/v1/policies", policy("drive_and_docs.nothing", directory.Values{"some": true})); err != nil || len(got.Details) == 0 {
		t.Errorf("a setting there isn't: %+v (%v)", got, err)
	}
}
