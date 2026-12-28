package v3

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/directory"
)

// An item open by its link, and what a folder open so holds, is told as it
// changes to who came to it, and to no one else who could open it had they
// the link: the changes list and a notification say nothing of it to them,
// not its ID either, which is the link. The same goes for the link taken off
// it and the item deleted. Who was given it hears of all of it.

// folderNamed is the folder an item is told to be in.
var folderNamed = regexp.MustCompile(`"parents": *\[[^\]]*\]`)

// newsOf reads a person's changes from a place in the log, as "+name" for one
// told as it is and "-name" for one told removed, and has the whole answer
// searched for what it doesn't tell.
func (w *historyWorld) newsOf(who, from string, items map[string]string) []string {
	w.t.Helper()
	body, read := w.do(who, "GET", Root+"changes?includeItemsFromAllDrives=true&supportsAllDrives=true&fields=*&pageSize=1000&pageToken="+from, "")
	told := []string{}
	for name, id := range items {
		found := false
		for _, one := range read["changes"].([]any) {
			change := one.(map[string]any)
			if change["fileId"] == id {
				found = true
				told = append(told, map[bool]string{false: "+", true: "-"}[change["removed"].(bool)]+name)
			}
		}
		if said := folderNamed.ReplaceAllString(body, ""); !found && (strings.Contains(said, id) || strings.Contains(said, name)) {
			w.t.Errorf("%s is told nothing of %s, and reads of it: %s", who, name, body)
		}
	}
	slices.Sort(told)
	return told
}

func (w *historyWorld) place(who string) string {
	_, start := w.do(who, "GET", Root+"changes/startPageToken", "")
	return start["startPageToken"].(string)
}

func (w *historyWorld) opens(who, id string) {
	w.do(who, "PATCH", Root+"files/"+id, `{"viewedByMeTime":"`+time.Now().UTC().Format(timeLayout)+`"}`)
}

// notified takes the notifications sent to people's addresses, by their name.
type notified struct {
	mutex sync.Mutex
	heard map[string]int
}

func (at *notified) RoundTrip(request *http.Request) (*http.Response, error) {
	at.mutex.Lock()
	defer at.mutex.Unlock()
	if request.Header.Get("X-Goog-Resource-State") == "change" {
		at.heard[strings.TrimSuffix(request.URL.Host, ".example.test")]++
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
}

// since waits until every change was looked over for the channels, and says
// who was told since it was last asked.
func (at *notified) since(w *historyWorld) []string {
	w.t.Helper()
	for turn := 0; ; turn++ {
		var behind int
		if err := w.api.store.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM channels WHERE waiting <> '' OR seen < (SELECT MAX(change_id) FROM changes)`).Scan(&behind); err != nil {
			w.t.Fatal(err)
		}
		if behind == 0 {
			break
		}
		if turn == 500 {
			w.t.Fatal("the channels were not looked over")
		}
		w.api.tellSoon()
		time.Sleep(10 * time.Millisecond)
	}
	at.mutex.Lock()
	defer at.mutex.Unlock()
	told := []string{}
	for who := range at.heard {
		told = append(told, who)
	}
	slices.Sort(told)
	at.heard = map[string]int{}
	return told
}

func TestALinkIsToldToWhoCameByItAlone(t *testing.T) {
	for _, link := range []string{`{"type":"anyone","role":"reader"}`, `{"type":"domain","role":"reader"}`,
		`{"type":"domain","role":"reader","allowFileDiscovery":true}`} {
		t.Run(link, func(t *testing.T) {
			w := newHistoryWorld(t)
			told := &notified{heard: map[string]int{}}
			w.api.UseOutside(&http.Client{Transport: told})
			folder, given := w.make("Quokka folder", FolderType, "root"), w.make("Bilby given.txt", "text/plain", "root")
			items := map[string]string{"Quokka folder": folder, "Bilby given": given, "Numbat alone": w.make("Numbat alone.txt", "text/plain", "root"),
				"Potoroo inside": w.make("Potoroo inside.txt", "text/plain", folder)}
			w.share(given, `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
			for _, who := range []string{"bob", "eve"} {
				w.do(who, "POST", Root+"changes/watch?pageToken="+w.place(who), `{"id":"of-`+who+`","type":"web_hook","address":"https://`+who+`.example.test/"}`)
			}
			told.since(w)
			links := map[string]string{}
			// Each step, and what bob, who was given one of them and opened none, and eve, who comes to them by their links, hear of it.
			step := func(what string, act func(), bobs, eves []string) {
				t.Helper()
				bob, eve := w.place("bob"), w.place("eve")
				act()
				if got := w.newsOf("bob", bob, items); !slices.Equal(got, bobs) {
					t.Errorf("%s: bob is told %v, want %v", what, got, bobs)
				}
				if got := w.newsOf("eve", eve, items); !slices.Equal(got, eves) {
					t.Errorf("%s: eve is told %v, want %v", what, got, eves)
				}
				want := []string{}
				if len(bobs) > 0 {
					want = append(want, "bob")
				}
				if len(eves) > 0 {
					want = append(want, "eve")
				}
				if got := told.since(w); !slices.Equal(got, want) {
					t.Errorf("%s: %v are notified, want %v", what, got, want)
				}
			}
			open := func() {
				for _, id := range []string{folder, items["Numbat alone"], given} {
					_, made := w.do("ann", "POST", Root+"files/"+id+"/permissions", link)
					links[id] = made["id"].(string)
				}
			}
			changes := 0
			change := func() {
				changes++
				for name, id := range items {
					w.do("ann", "PATCH", Root+"files/"+id, `{"description":"`+name+` changed `+strconv.Itoa(changes)+`"}`)
				}
			}
			all := []string{"+Bilby given", "+Numbat alone", "+Potoroo inside", "+Quokka folder"}
			step("opened by a link", open, all[:1], []string{})
			step("changed, before eve comes", change, all[:1], []string{})
			step("eve comes", func() {
				for _, id := range []string{folder, items["Numbat alone"], given} {
					w.opens("eve", id)
				}
			}, all[:1], []string{"+Bilby given", "+Numbat alone", "+Quokka folder"})
			step("changed", change, all[:1], all)
			step("one more put in the folder", func() { items["Dunnart later"] = w.make("Dunnart later.txt", "text/plain", folder) }, []string{}, []string{"+Dunnart later"})
			step("the links taken off", func() {
				for id, permission := range links {
					w.do("ann", "DELETE", Root+"files/"+id+"/permissions/"+permission, "")
				}
			}, all[:1], []string{"-Bilby given", "-Numbat alone", "-Quokka folder"})
			step("changed with no link", change, all[:1], []string{"-Bilby given", "-Numbat alone", "-Quokka folder"})
			step("opened again", open, all[:1], []string{"+Bilby given", "+Numbat alone", "+Quokka folder"})
			step("deleted", func() {
				for _, id := range []string{folder, items["Numbat alone"], given} {
					w.do("ann", "DELETE", Root+"files/"+id, "")
				}
			}, []string{"-Bilby given"}, []string{"-Bilby given", "-Dunnart later", "-Numbat alone", "-Potoroo inside", "-Quokka folder"})
		})
	}
}

// A folder once opened by its link lets no one in to what it holds since the
// link was taken off it: one of these with a link of its own, and one with
// none, are as unknown to them as any.
func TestAFolderOnceOpenedTellsNothingMore(t *testing.T) {
	w := newHistoryWorld(t)
	folder := w.make("Once open", FolderType, "root")
	_, made := w.do("ann", "POST", Root+"files/"+folder+"/permissions", `{"type":"anyone","role":"reader"}`)
	w.opens("eve", folder)
	w.do("ann", "DELETE", Root+"files/"+folder+"/permissions/"+made["id"].(string), "")
	from := w.place("eve")
	items := map[string]string{"Has a link": w.make("Has a link.txt", "text/plain", folder), "Has none": w.make("Has none.txt", "text/plain", folder)}
	w.share(items["Has a link"], `{"type":"anyone","role":"reader"}`)
	if got := w.newsOf("eve", from, items); len(got) > 0 {
		t.Errorf("eve is told %v of a folder she no longer sees into", got)
	}
}

// What goes from a person is told them, whether a link still opens it or not:
// one taken out of a folder they see, one no longer given to them, and what
// they opened in a folder whose link let them in to it as that goes.
func TestWhatALinkStillOpensIsToldAsItGoes(t *testing.T) {
	w := newHistoryWorld(t)
	shared, private := w.make("Shared", FolderType, "root"), w.make("Private", FolderType, "root")
	items := map[string]string{"Moved out": w.make("Moved out.txt", "text/plain", shared), "Not given": w.make("Not given.txt", "text/plain", "root")}
	w.share(shared, `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
	for _, id := range items {
		w.share(id, `{"type":"anyone","role":"reader"}`)
	}
	w.share(items["Not given"], `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
	from := w.place("bob")
	w.do("ann", "PATCH", Root+"files/"+items["Moved out"]+"?addParents="+private+"&removeParents="+shared, `{}`)
	w.do("ann", "DELETE", Root+"files/"+items["Not given"]+"/permissions/bob", "")
	if got := w.newsOf("bob", from, items); !slices.Equal(got, []string{"+Moved out", "+Not given"}) {
		t.Errorf("bob is told %v of what went from him and has a link still", got)
	}

	for _, link := range []string{`{"type":"anyone","role":"reader"}`, `{"type":"domain","role":"reader"}`} {
		folder := w.make("Linked", FolderType, "root")
		within := w.make("Within", FolderType, folder)
		file := w.make("Only this.txt", "text/plain", within)
		_, made := w.do("ann", "POST", Root+"files/"+folder+"/permissions", link)
		w.opens("eve", file)
		bob, eve, items := w.place("bob"), w.place("eve"), map[string]string{"Linked": folder, "Within": within, "Only this": file}
		w.do("ann", "DELETE", Root+"files/"+folder+"/permissions/"+made["id"].(string), "")
		if got := w.newsOf("eve", eve, items); !slices.Equal(got, []string{"-Only this"}) {
			t.Errorf("%s: eve, who opened a file in the folder, is told %v", link, got)
		}
		if got := w.newsOf("bob", bob, items); len(got) > 0 {
			t.Errorf("%s: bob, who opened nothing, is told %v", link, got)
		}
	}
}

// Who has something of what is in a folder they never could see hears nothing
// of the folder, wherever it goes and whatever link is taken off it, nor of
// one whose access was limited in a folder they do see.
func TestAFolderNeverSeenIsNotNamedAsItGoes(t *testing.T) {
	anyone, company := `{"type":"anyone","role":"reader"}`, `{"type":"domain","role":"reader"}`
	toBob := `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`
	for _, one := range []struct {
		what, who string
		// file is how what is in the folder is shared, and around the folder that one is in, "" for none.
		file, around string
		limited      bool
		act          func(w *historyWorld, folder, around, other string)
	}{
		{what: "a private folder moved, a file in it opened by a link", who: "eve", file: anyone},
		{what: "a private folder moved, a file in it given", who: "bob", file: toBob},
		{what: "a folder that left one open to the organization, seen from outside it", who: "out", file: anyone, around: company},
		{what: "a limited folder that left one given", who: "bob", around: toBob, limited: true},
		{what: "the organization's link taken off, seen from outside it", who: "out", file: anyone, act: func(w *historyWorld, folder, _, _ string) {
			_, made := w.do("ann", "POST", Root+"files/"+folder+"/permissions", company)
			w.do("ann", "DELETE", Root+"files/"+folder+"/permissions/"+made["id"].(string), "")
		}},
	} {
		t.Run(one.what, func(t *testing.T) {
			w := newHistoryWorld(t)
			around, other := "root", w.make("Other", FolderType, "root")
			if one.around != "" {
				around = w.make("Around", FolderType, "root")
				w.share(around, one.around)
			}
			folder := w.make("Numbat box", FolderType, around)
			if one.limited {
				w.do("ann", "PATCH", Root+"files/"+folder, `{"inheritedPermissionsDisabled":true}`)
			}
			if one.file != "" {
				file := w.make("Within.txt", "text/plain", folder)
				w.share(file, one.file)
				w.opens(one.who, file)
			}
			from := w.place(one.who)
			if one.act != nil {
				one.act(w, folder, around, other)
			} else {
				w.do("ann", "PATCH", Root+"files/"+folder+"?addParents="+other+"&removeParents="+around, `{}`)
			}
			if got := w.newsOf(one.who, from, map[string]string{"Numbat box": folder, "Other": other}); len(got) > 0 {
				t.Errorf("%s is told %v", one.who, got)
			}
		})
	}
}

// Who comes into a group, or leaves it, hears of what a target audience it is
// in may open by a link only where they came to it: the others aren't named
// to them, not in the token of the next page either.
func TestAnAudiencesLinkIsNotNamedToWhoComesOrLeaves(t *testing.T) {
	w, ctx := newHistoryWorld(t), context.Background()
	audience, err := w.api.directory.PutAudience(ctx, directory.TargetAudience{Name: "Sales", Groups: []string{"sales"}})
	if err != nil {
		t.Fatal(err)
	}
	shared := func(name, permission string, values ...any) string {
		id := w.make(name, "text/plain", "root")
		if _, err := w.api.store.DB().ExecContext(ctx, `INSERT INTO permissions (id, file_id, role, created_time, type, domain, group_id)
			VALUES (?1, ?1, 'reader', '2026-01-01T00:00:00.000Z', `+permission+`)`, append([]any{id}, values...)...); err != nil {
			t.Fatal(err)
		}
		return id
	}
	items, untold := map[string]string{}, map[string]string{}
	for _, name := range []string{"Quoll", "Bilby", "Numbat", "Dunnart", "Potoroo"} {
		untold[name] = shared(name+" untold", `'domain', ?2, NULL`, audience.Domain(""))
	}
	items["Opened"] = shared("Opened", `'domain', ?2, NULL`, audience.Domain(""))
	items["Given"] = shared("Given", `'group', NULL, 'sales'`)
	w.share(items["Opened"], `{"type":"anyone","role":"reader"}`)
	w.opens("bob", items["Opened"])
	for _, gone := range []int{0, 1} {
		w.api.checks.InCompanyGroups = func(context.Context, string) ([]string, error) { return []string{"sales"}[:1-gone], nil }
		from := w.place("bob")
		// The group and the target audience it is in have a line each (followGroups).
		for _, of := range []string{"sales", audience.Domain("")} {
			if _, err := w.api.store.DB().ExecContext(ctx, `INSERT INTO changes (change_type, removed, time, member_id, group_id) VALUES ('file', ?, ?, 'bob', ?)`, gone, Now(), of); err != nil {
				t.Fatal(err)
			}
		}
		told := []string{}
		for from != "" {
			body, read := w.do("bob", "GET", Root+"changes?fields=*&pageSize=1&pageToken="+from, "")
			for name, id := range untold {
				if strings.Contains(body, id) || strings.Contains(body, name) {
					t.Errorf("bob reads of %s: %s", name, body)
				}
			}
			for name, id := range items {
				for _, one := range read["changes"].([]any) {
					if one.(map[string]any)["fileId"] == id {
						told = append(told, name)
					}
				}
			}
			from, _ = read["nextPageToken"].(string)
		}
		slices.Sort(told)
		if want := []string{"Given", "Opened"}; !slices.Equal(told, want) {
			t.Errorf("gone %d: bob is told %v, want %v", gone, told, want)
		}
	}
}

// Who opened one file in a folder by its link, or was given it, hears of that
// file as what the folder lets them do with it changes, as the folder is
// renamed and as it goes to the trash, never of the folder by name or ID, and
// of nothing else in it; who has nothing in it hears nothing.
func TestAFolderTellsWhoHasSomethingInIt(t *testing.T) {
	w := newHistoryWorld(t)
	folder := w.make("Holding", FolderType, "root")
	opened, given := w.make("Opened.txt", "text/plain", folder), w.make("Given.txt", "text/plain", folder)
	_, made := w.do("ann", "POST", Root+"files/"+folder+"/permissions", `{"type":"anyone","role":"reader"}`)
	w.opens("eve", opened)
	w.share(given, `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
	items := map[string]string{"Holding": folder, "Opened": opened, "Given": given}
	permission := Root + "files/" + folder + "/permissions/" + made["id"].(string)
	step := func(what string, act func(), eves, bobs []string) {
		t.Helper()
		from := map[string]string{"eve": w.place("eve"), "bob": w.place("bob"), "out": w.place("out")}
		act()
		for who, want := range map[string][]string{"eve": eves, "bob": bobs, "out": {}} {
			if got := w.newsOf(who, from[who], items); !slices.Equal(got, want) {
				t.Errorf("%s: %s is told %v, want %v", what, who, got, want)
			}
		}
	}
	eves, bobs := []string{"+Opened"}, []string{"+Given"}
	step("its link lets them edit", func() { w.do("ann", "PATCH", permission, `{"role":"writer"}`) }, eves, bobs)
	step("and read alone again", func() { w.do("ann", "PATCH", permission, `{"role":"reader"}`) }, eves, bobs)
	step("renamed", func() { w.do("ann", "PATCH", Root+"files/"+folder, `{"name":"Holding more"}`) }, eves, bobs)
	step("one more put in it", func() { items["Later"] = w.make("Later.txt", "text/plain", folder) }, []string{}, []string{})
	step("in the trash", func() { w.do("ann", "PATCH", Root+"files/"+folder, `{"trashed":true}`) }, eves, bobs)
	step("its link taken off", func() { w.do("ann", "DELETE", permission, "") }, []string{"-Opened"}, bobs)
	step("changed since", func() { w.do("ann", "PATCH", Root+"files/"+folder, `{"description":"private now"}`) }, []string{}, []string{})
}

// Who was given one file, or opened it by its link, in a folder whose own link
// opens it to anyone is told nowhere which folder that is: its ID is the link.
// Once they opened the folder, or were given it, every answer tells it as
// before, and so does one to a request that names the folder itself.
func TestAnItemsFolderIsToldToWhoCameToIt(t *testing.T) {
	w := newHistoryWorld(t)
	folder := w.make("Numbat box", FolderType, "root")
	file, other := w.make("Given.txt", "text/plain", folder), w.make("Bilby other.txt", "text/plain", folder)
	w.share(folder, `{"type":"anyone","role":"writer"}`)
	w.share(file, `{"type":"user","role":"writer","emailAddress":"bob@synthetic.test"}`)
	w.opens("eve", file)
	const all = "&fields=*&includeItemsFromAllDrives=true&supportsAllDrives=true"
	answers := func(who, from string) map[string]string {
		said := map[string]string{}
		for what, address := range map[string]string{
			"the file": Root + "files/" + file + "?" + all[1:], "all they see": Root + "files?q=trashed=false" + all, "found by name": Root + "files?q=" + url.QueryEscape("name contains 'Given'") + all,
			"its permissions": Root + "files/" + file + "/permissions?" + all[1:], "its changes": Root + "changes?pageToken=" + from + all, "one page of them": Root + "changes?pageSize=1&pageToken=" + from + all,
		} {
			said[what], _ = w.do(who, "GET", address, "")
		}
		said["its history"], _ = w.do(who, "POST", activityQueryPath, `{"itemName":"items/`+file+`"}`)
		said["their history"], _ = w.do(who, "POST", activityQueryPath, `{"leafenEverywhere":true}`)
		said["changed by them"], _ = w.do(who, "PATCH", Root+"files/"+file+"?fields=*", `{"description":"by `+who+`"}`)
		return said
	}
	names := func(body string) bool {
		return strings.Contains(body, folder) || strings.Contains(body, "Numbat") || strings.Contains(body, other) || strings.Contains(body, "Bilby")
	}
	for _, who := range []string{"bob", "eve"} {
		from := w.place(who)
		w.do("ann", "PATCH", Root+"files/"+folder, `{"description":"`+who+`"}`)
		w.do("ann", "PATCH", Root+"files/"+file, `{"name":"Given `+who+`.txt"}`)
		for what, body := range answers(who, from) {
			if names(body) {
				t.Errorf("%s, who came to the file alone, reads in %s: %s", who, what, body)
			}
		}
		// They aren't said to take it out of a folder they aren't told of.
		_, read := w.do(who, "GET", Root+"files/"+file+"?fields=capabilities", "")
		if may := read["capabilities"].(map[string]any); may["canEdit"] != true || may["canMoveItemWithinDrive"] != false || may["canRemoveMyDriveParent"] != false {
			t.Errorf("%s may do %v with the file", who, may)
		}
		// A copy goes where they find it.
		if _, copied := w.do(who, "POST", Root+"files/"+file+"/copy?fields=parents", `{}`); slices.Contains(copied["parents"].([]any), any(folder)) {
			t.Errorf("%s's copy goes in a folder nobody told them of", who)
		}
		_, list := w.do(who, "GET", Root+"files?fields=files(parents)&q="+url.QueryEscape("'"+folder+"' in parents"), "")
		for _, one := range list["files"].([]any) {
			if above := one.(map[string]any)["parents"]; !reflect.DeepEqual(above, []any{folder}) {
				t.Errorf("a list of what is in the folder says it is in %v to %s", above, who)
			}
		}
	}
	if body, _ := w.do("ann", "GET", Root+"files/"+file+"?fields=parents", ""); !strings.Contains(body, folder) {
		t.Errorf("its owner reads %s", body)
	}
	w.opens("eve", folder)
	w.share(folder, `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
	for _, who := range []string{"bob", "eve"} {
		from := w.place(who)
		w.do("ann", "PATCH", Root+"files/"+file, `{"name":"Given `+who+` again.txt"}`)
		said := answers(who, from)
		for _, what := range []string{"the file", "all they see", "its changes", "its history", "changed by them"} {
			if !strings.Contains(said[what], folder) {
				t.Errorf("%s, who came to the folder, isn't told it in %s: %s", who, what, said[what])
			}
		}
	}
}

// Who edits a folder by its link alone, and is told nowhere that an item given
// to them is in it, takes the item out of it no more than their answer says
// they may, whatever folder a request to move it leaves out or names instead:
// it would be gone from the folder with nobody knowing which. Whoever names the
// folder, was given it or opened it moves the item as before.
func TestAnItemStaysInAFolderItsEditorIsNotToldOf(t *testing.T) {
	w := newHistoryWorld(t)
	folder := w.make("Numbat box", FolderType, "root")
	file := w.make("Given.txt", "text/plain", folder)
	w.share(folder, `{"type":"anyone","role":"writer"}`)
	w.share(file, `{"type":"user","role":"writer","emailAddress":"bob@synthetic.test"}`)
	_, made := w.do("bob", "POST", Root+"files?fields=id", `{"name":"Bob's","mimeType":"`+FolderType+`"}`)
	own := made["id"].(string)
	moves := func(rest string) bool {
		if answer := w.ask("bob", "PATCH", Root+"files/"+file+"?fields=parents&addParents="+own+rest, `{}`); strings.Contains(answer.Body.String(), folder) {
			t.Errorf("a move with %q names the folder: %s", rest, answer.Body)
		}
		_, now := w.do("ann", "GET", Root+"files/"+file+"?fields=parents", "")
		in, _ := now["parents"].([]any)
		return !slices.Contains(in, any(folder))
	}
	for _, rest := range []string{"", "&removeParents=" + own, "&removeParents=root"} {
		if moves(rest) {
			t.Fatalf("a move with %q took it out of the folder", rest)
		}
	}
	back := func(what string) {
		t.Helper()
		if !moves("&removeParents=" + folder) {
			t.Fatalf("%s, it isn't moved out of the folder", what)
		}
		w.do("ann", "PATCH", Root+"files/"+file+"?addParents="+folder+"&removeParents="+own, `{}`)
	}
	back("the folder named")
	w.opens("bob", folder)
	if !moves("&removeParents=root") {
		t.Fatal("whoever opened the folder can't move what is in it, a folder it left named")
	}
}
