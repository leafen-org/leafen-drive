package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// TestSettingsAskedByWhatChanges: a change to what goes by the same name — an
// app, a target audience — or to the last of many domains is never asked about
// as nothing changed, and all of it is said.
func TestSettingsAskedByWhatChanges(t *testing.T) {
	w := newHistoryWorld(t)
	ctx := context.Background()
	w.api.checks.Administrator = func(_ context.Context, id string) (bool, error) { return id == "ann", nil }
	apps := []InstalledApp{{ID: "app-good", Name: "Reports"}, {ID: "app-evil", Name: "Reports"}, {ID: "app-notes", Name: "Notes"}}
	w.api.installedApps = func(context.Context, string, bool) ([]InstalledApp, error) { return apps, nil }
	units, err := w.api.directory.Units(ctx)
	if err != nil {
		t.Fatal(err)
	}
	top := units.Top().ID
	ask := func(method, path string, body any) string {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		request.Header.Set("Content-Type", "application/json")
		got, err := w.api.AppQuestion(request.WithContext(account.NewContext(request.Context(), historyPeople["ann"])), "en")
		if err != nil {
			t.Fatalf("%s %s: %v", path, raw, err)
		}
		for _, line := range got.Details {
			// Past it, a line's end is cut off where it is shown.
			if len([]rune(line)) > 500 {
				t.Errorf("a line of %d letters: %q", len([]rune(line)), line)
			}
		}
		return strings.Join(got.Details, "\n")
	}
	policy := func(settingType string, value directory.Values) string {
		return ask("POST", "/drive/v1/policies", map[string]any{"policyQuery": map[string]any{"orgUnit": "orgUnits/" + top}, "setting": map[string]any{"type": "settings/" + settingType, "value": value}})
	}
	set := func(settingType string, value directory.Values) {
		if _, err := w.api.directory.Set(ctx, top, settingType, value); err != nil {
			t.Fatal(err)
		}
	}
	says := func(got string, want ...string) {
		for _, one := range want {
			if !strings.Contains(got, one) {
				t.Errorf("%q doesn't say %q", got, one)
			}
		}
		if strings.Contains(got, "as it is now") {
			t.Errorf("%q says nothing changes", got)
		}
	}

	const access = "drive_and_docs.app_access"
	says(policy(access, directory.Values{"trustedApps": []string{"app-evil"}}), "Trusted: None → Reports (app-evil)")
	set(access, directory.Values{"trustedApps": []any{"app-good"}})
	says(policy(access, directory.Values{"trustedApps": []string{"app-evil"}}), "Trusted: Reports (app-good) → Reports (app-evil)")
	if got := policy(access, directory.Values{"trustedApps": []string{"app-good"}}); !strings.HasSuffix(got, "Trusted: Reports (app-good) (as it is now)") {
		t.Errorf("an app trusted already: %q", got)
	}
	says(policy("drive_and_docs.user_storage_limit", directory.Values{"limitBytes": float64(5<<30 + 1)}), "None → ")

	domains := []string{}
	for at := range 60 {
		domains = append(domains, fmt.Sprintf("partner%02d.example", at))
	}
	const path = "/drive/admin/leafen/v1/allowlistedDomains"
	says(ask("PUT", path, map[string]any{"domains": domains}), domains...)
	if _, err := w.api.directory.SetDomains(ctx, domains); err != nil {
		t.Fatal(err)
	}
	says(ask("PUT", path, map[string]any{"domains": append(slices.Clone(domains[1:]), "@Evil.example")}), "added evil.example · removed partner00.example · 59 unchanged")
	slices.Reverse(domains)
	if got := ask("PUT", path, map[string]any{"DOMAINS": domains}); !strings.HasSuffix(got, "and 55 more (as it is now)") {
		t.Errorf("the domains there are: %q", got)
	}
	// What has no line of its own is all said too.
	groups := []string{}
	for at := range 60 {
		groups = append(groups, fmt.Sprintf("group-%02d", at))
	}
	says(ask("POST", "/drive/admin/leafen/v1/customDirectories", map[string]any{"name": "Everyone else", "groupIds": groups}), groups...)
}
