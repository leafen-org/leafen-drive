package v3

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/directory"
)

// partBytes is a part as the server hands it to a service.
type partBytes struct{ *bytes.Reader }

func (partBytes) Close() error { return nil }

func opens(part []byte) func() (bringin.Opened, error) {
	return func() (bringin.Opened, error) { return partBytes{bytes.NewReader(part)}, nil }
}

func (w *linkWorld) pack(who, id string) []byte {
	w.t.Helper()
	out := bytes.Buffer{}
	packed, err := w.api.BringPack(context.Background(), bringin.Packing{By: linkPeople[who], Thing: bringin.Thing{Kind: bringin.KindFiles, ID: id}, Out: &out})
	if err != nil || packed.Version != bringVersion {
		w.t.Fatalf("packed as %+v: %v", packed, err)
	}
	if holds, err := w.api.BringLook(context.Background(), bringin.Looking{Open: opens(out.Bytes())}); err != nil || fmt.Sprint(holds) != fmt.Sprint(packed.Holds) {
		w.t.Fatalf("packed as holding %+v, and it holds %+v: %v", packed.Holds, holds, err)
	}
	return out.Bytes()
}

// bring brings a part in to its end, looking at the place before each turn's.
func (w *linkWorld) bring(bringing bringin.Bringing, before func()) (bringin.Brought, json.RawMessage) {
	w.t.Helper()
	for turns := 0; turns < 100; turns++ {
		before()
		turn, err := w.api.BringPart(context.Background(), bringing)
		if err != nil {
			w.t.Fatalf("turn %d: %v", turns, err)
		}
		if turn.End != nil {
			return *turn.End, bringing.State
		}
		bringing.State = turn.State
	}
	w.t.Fatal("it doesn't end")
	return bringin.Brought{}, nil
}

func (w *linkWorld) names(who, folder string) []string {
	w.t.Helper()
	names := []string{}
	for _, each := range w.do(who, "GET", inFolderQuery(folder), "")["files"].([]any) {
		names = append(names, each.(map[string]any)["name"].(string))
	}
	slices.Sort(names)
	return names
}

// give has bob hold a role on ann's item, and no other.
func (w *linkWorld) give(id, role string) {
	w.t.Helper()
	w.api.checks.AccountByEmail = func(_ context.Context, email string) (string, bool, error) {
		return "bob", email == linkPeople["bob"].Email, nil
	}
	w.do("ann", "POST", Root+"files/"+id+"/permissions?sendNotificationEmail=false", `{"type":"user","role":"`+role+`","emailAddress":"bob@synthetic.test"}`)
}

func refusedWith(err error, code string) bool {
	refusal := new(bringin.Refusal)
	return errors.As(err, &refusal) && refusal.Code == "LEAFEN_DRIVE_"+code
}

// macros is an office document with a macro in it.
func macros(t *testing.T) string {
	t.Helper()
	made := bytes.Buffer{}
	archive := zip.NewWriter(&made)
	for _, name := range []string{"[Content_Types].xml", "word/document.xml", "word/vbaProject.bin"} {
		if into, err := archive.Create(name); err != nil {
			t.Fatal(err)
		} else if _, err := io.WriteString(into, "synthetic"); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return made.String()
}

// A folder shared by a link stands in another server's drive as it is now,
// all at once and whoever brought it in's: nothing goes with it of who made
// it, was given it or spoke of it, nor what a link to it wouldn't have opened,
// and nothing that could run comes in unasked. It goes again at once too.
func TestAFolderGoesToAnotherDrive(t *testing.T) {
	from, to := newLinkWorld(t), newLinkWorld(t)
	from.do("bob", "GET", Root+"about?fields=user", "")
	kit := from.folder("Kit", "")
	forms := from.folder("Forms", kit)
	from.folder("Empty", kit)
	from.file("Club form.docx", wordType, "words of the form", forms)
	notes := from.file("Notes.txt", "text/plain", "first words", kit)
	from.ask("ann", "PATCH", UploadAlias+"files/"+notes+"?uploadType=media", "text/plain", "second words")
	from.file("Budget.docx", wordType, macros(t), kit)
	from.file("Receipt.pdf", "application/pdf", "MZ"+strings.Repeat("\x00", 58)+"\x40\x00\x00\x00PE\x00\x00 a program called a receipt", kit)
	private := from.folder("Private", kit)
	closed := from.file("Salaries.txt", "text/plain", "closed words", private)
	from.do("ann", "PATCH", Root+"files/"+private, `{"inheritedPermissionsDisabled":true}`)
	from.do("ann", "POST", Root+"files", `{"name":"Elsewhere","mimeType":"`+ShortcutType+`","parents":["`+kit+`"],"shortcutDetails":{"targetId":"`+closed+`"}}`)
	from.do("ann", "POST", Root+"files/"+notes+"/comments?fields=id", `{"content":"said of it"}`)
	from.give(kit, "writer")

	ctx, thing := context.Background(), bringin.Thing{Kind: bringin.KindFiles, ID: kit}
	offer, err := from.api.BringOffer(ctx, linkPeople["ann"], thing, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprintf("%s %v %v %s %d", offer.Title, offer.Goes.Counts, offer.Stays, offer.Needs[1].Service, len(offer.Goes.Risky)); said != "Kit [{files 4} {folders 3}] [{comments 1} {versions 1} {people 1} {shortcuts 1} {closed 1}] office 2" {
		t.Errorf("the offer says %s", said)
	}
	part := from.pack("ann", kit)
	for _, stays := range []string{"nn Synthetic", "synthetic.test", "said of it", "closed words", "Salaries", "Private", "Elsewhere", "first words", kit, notes} {
		if bytes.Contains(part, []byte(stays)) {
			t.Errorf("%q goes along", stays)
		}
	}
	look := bringin.Looking{By: linkPeople["bob"], Part: bringin.Part{N: 1, Holds: bringin.Contents{Counts: []bringin.Count{{Of: "files", N: 1}}}}, Open: opens(part)}
	holds, err := to.api.BringLook(ctx, look)
	if err != nil || fmt.Sprint(holds.Counts) != fmt.Sprint(offer.Goes.Counts) || len(holds.Risky) != len(offer.Goes.Risky) {
		t.Errorf("it holds %+v (%v), not what was offered", holds, err)
	}

	to.do("bob", "GET", Root+"about?fields=user", "")
	place := to.do("bob", "POST", Root+"files", `{"name":"Received","mimeType":"`+FolderType+`"}`)["id"].(string)
	// Whatever access the organization gives what people make: what comes in is theirs alone.
	if _, err := to.shared.Set(ctx, to.top, generalAccessDefault, directory.Values{"defaultFileAccess": "PRIMARY_AUDIENCE_WITH_LINK"}); err != nil {
		t.Fatal(err)
	}
	bringing := bringin.Bringing{ID: "bringing", By: "bob", Part: bringin.Part{N: 1}, Open: opens(part), Place: place}
	made := func() int {
		var count int
		if err := to.api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	was := made()
	brought, last := to.bring(bringing, func() {
		if made() != was {
			t.Error("some of it is there before all of it")
		}
	})
	if said := fmt.Sprint(to.names("bob", place)); said != "[Kit]" {
		t.Errorf("the folder has %s", said)
	}
	top := broughtID("bringing", 1, 1)
	if said := fmt.Sprint(to.names("bob", top)); said != "[Empty Forms Notes.txt]" || brought.Opens != "/drive/folders/"+top {
		t.Errorf("Kit has %s, and opens at %s", said, brought.Opens)
	}
	if len(brought.LeftOut) != 2 {
		t.Errorf("left out: %+v", brought.LeftOut)
	}
	for number, words := range map[int]string{5: "second words", 7: "words of the form"} {
		if read := to.ask("bob", "GET", Root+"files/"+broughtID("bringing", 1, number)+"?alt=media", "", "").Body.String(); read != words {
			t.Errorf("a file reads %q, not %q", read, words)
		}
	}
	var others, versions, comments int
	if err := to.api.store.DB().QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM permissions WHERE role <> 'owner') + (SELECT COUNT(*) FROM files WHERE owner_id <> 'bob'),
		(SELECT COUNT(*) FROM revisions), (SELECT COUNT(*) FROM comments)`).Scan(&others, &versions, &comments); err != nil || others != 0 || versions != 2 || comments != 0 {
		t.Errorf("others' access %d, versions %d, comments %d: %v", others, versions, comments, err)
	}

	// The turn that made it, once more: the server stopped before it kept that it had.
	now := made()
	bringing.State = last
	again, err := to.api.BringPart(ctx, bringing)
	if err != nil || again.End == nil || string(again.End.Ref) != string(brought.Ref) || again.End.Opens != brought.Opens || made() != now {
		t.Errorf("the last turn again: %+v (%v), with %d items for %d", again, err, made(), now)
	}
	// One moved elsewhere goes too.
	to.do("bob", "PATCH", Root+"files/"+broughtID("bringing", 1, 4)+"?addParents=root&removeParents="+top, `{}`)
	for turns := 0; turns < 2; turns++ {
		if undone, err := to.api.BringUndo(ctx, "bob", "bringing", brought, nil); err != nil || undone.End == nil || len(undone.End.LeftOut) != 0 {
			t.Errorf("put away: %+v (%v)", undone, err)
		}
	}
	var stand int
	if err := to.api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE origin_source = 'link:bringing' AND trashed = 0`).Scan(&stand); err != nil || stand != 0 {
		t.Errorf("%d items still stand: %v", stand, err)
	}
	if made() != now {
		t.Error("putting it away deleted something for good")
	}
}

// What could run comes in where the person chose it, and nothing else of it.
func TestWhatCouldRunComesInAsChosen(t *testing.T) {
	from, to := newLinkWorld(t), newLinkWorld(t)
	part := from.pack("ann", from.file("Budget.docx", wordType, macros(t), "root"))
	to.do("bob", "GET", Root+"about?fields=user", "")
	bringing := bringin.Bringing{By: "bob", Part: bringin.Part{N: 1}, Open: opens(part)}
	var brought bringin.Brought
	// However its first turn is told that there was none before it.
	for id, none := range map[string]json.RawMessage{"nil": nil, "null": json.RawMessage("null"), "empty": json.RawMessage("{}")} {
		bringing.ID, bringing.State = id, none
		brought, _ = to.bring(bringing, func() {})
		if len(brought.LeftOut) != 1 || brought.LeftOut[0].Name != "Budget.docx" || len(to.names("bob", "root")) != 0 {
			t.Errorf("unasked, its state %s: %+v, and My Drive has %v", id, brought, to.names("bob", "root"))
		}
	}
	bringing.State = nil
	bringing.ID, bringing.Take = "taken", []string{"1"}
	if brought, _ = to.bring(bringing, func() {}); len(brought.LeftOut) != 0 || fmt.Sprint(to.names("bob", "root")) != "[Budget.docx]" {
		t.Errorf("chosen: %+v, and My Drive has %v", brought, to.names("bob", "root"))
	}
}

// Whoever may open a file to anyone with the link may let another Leafen take
// it, and nobody else.
func TestWhoLetsAnotherLeafenTake(t *testing.T) {
	w := newLinkWorld(t)
	w.do("bob", "GET", Root+"about?fields=user", "")
	id := w.file("Notes.txt", "text/plain", "words", "root")
	offers := func(who string) error {
		_, err := w.api.BringOffer(context.Background(), linkPeople[who], bringin.Thing{Kind: bringin.KindFiles, ID: id}, false, false)
		if packed := func() error {
			_, err := w.api.BringPack(context.Background(), bringin.Packing{By: linkPeople[who], Thing: bringin.Thing{ID: id}, Out: io.Discard})
			return err
		}(); fmt.Sprint(packed) != fmt.Sprint(err) {
			t.Errorf("%s is offered it with %v, and packs it with %v", who, err, packed)
		}
		return err
	}
	if err := offers("bob"); !refusedWith(err, "TAKE_GONE") {
		t.Errorf("one who doesn't see it: %v", err)
	}
	w.give(id, "reader")
	if err := offers("bob"); !refusedWith(err, "TAKE_NOT_YOURS") {
		t.Errorf("one who only reads it: %v", err)
	}
	if err := offers("ann"); err != nil {
		t.Errorf("its owner: %v", err)
	}
	if _, err := w.shared.Set(context.Background(), w.top, externalSharing, directory.Values{"externalSharingMode": "DISALLOWED"}); err != nil {
		t.Fatal(err)
	}
	if err := offers("ann"); !refusedWith(err, "TAKE_KEPT") {
		t.Errorf("its owner, where the organization shares nothing outside: %v", err)
	}
	w.do("ann", "PATCH", Root+"files/"+id, `{"trashed":true}`)
	if err := offers("ann"); !refusedWith(err, "TAKE_GONE") {
		t.Errorf("in the trash: %v", err)
	}
}

// A part made by hand is refused before anything is kept, however it is wrong.
func TestAPartMadeByHand(t *testing.T) {
	w := newLinkWorld(t)
	w.do("bob", "GET", Root+"about?fields=user", "")
	type entry struct {
		name, body string
		method     uint16
	}
	write := func(list string, entries ...entry) []byte {
		out := bytes.Buffer{}
		archive := zip.NewWriter(&out)
		for _, one := range append(entries, entry{name: bringListName, body: list}) {
			into, err := archive.CreateHeader(&zip.FileHeader{Name: one.name, Method: one.method})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(into, one.body); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	const words = `"bytes":5,"sha256":"3a9ae2ed0ea6a23b8d8a8ea2a0b5b5a3b6e1f3c9f8a3b4e3e1f5a6b7c8d9e0f1"`
	listed := func(items string) string { return `{"format":"leafen.drive.files","items":[` + items + `]}` }
	folder, one := `{"name":"a","folder":true}`, entry{name: "files/2", body: "words"}
	for name, part := range map[string][]byte{
		"no archive":               []byte("synthetic"),
		"nothing":                  {},
		"no list":                  write(`{}`),
		"another format":           write(`{"format":"leafen.share","items":[` + folder + `]}`),
		"no items":                 write(listed("")),
		"packed":                   write(listed(folder+`,{"in":1,"name":"b",`+words+`}`), entry{"files/2", "words", zip.Deflate}),
		"said twice":               write(listed(folder+`,{"in":1,"name":"b",`+words+`}`), one, one),
		"said nowhere":             write(listed(folder), one),
		"an entry missing":         write(listed(folder + `,{"in":1,"name":"b",` + words + `}`)),
		"another length":           write(listed(folder+`,{"in":1,"name":"b","bytes":500}`), one),
		"in itself":                write(listed(folder + `,{"in":2,"name":"b","folder":true}`)),
		"in what comes after it":   write(listed(folder + `,{"in":3,"name":"b","folder":true},{"in":2,"name":"c","folder":true}`)),
		"in a file":                write(listed(`{"name":"a",`+words+`},{"in":1,"name":"b","folder":true}`), entry{name: "files/1", body: "words"}),
		"two at the top":           write(listed(folder + `,{"name":"b","folder":true}`)),
		"a name that says nothing": write(listed(`{"name":" \u200b","folder":true}`)),
		"a name twice":             write(listed(`{"name":"seen","name":"a","folder":true}`)),
		"what is no text":          write(listed("{\"name\":\"\xff\",\"folder\":true}")),
		"other bytes":              write(listed(folder+`,{"in":1,"name":"b",`+words+`}`), one),
	} {
		_, err := w.api.BringLook(context.Background(), bringin.Looking{Open: opens(part)})
		if name != "other bytes" && !refusedWith(err, "BRING_BROKEN") {
			t.Errorf("%s: looked at, %v", name, err)
		}
		bringing := bringin.Bringing{ID: name, By: "bob", Part: bringin.Part{N: 1}, Open: opens(part)}
		if _, err := w.api.BringPart(context.Background(), bringing); !refusedWith(err, "BRING_BROKEN") {
			t.Errorf("%s: brought in, %v", name, err)
		}
	}
	if names := w.names("bob", "root"); len(names) != 0 {
		t.Errorf("My Drive has %v", names)
	}
}

// Each turn asks again what the person may do, and what was kept for a part
// and let go of meanwhile is kept again.
func TestAPartBroughtInOverDays(t *testing.T) {
	from, to := newLinkWorld(t), newLinkWorld(t)
	ctx := context.Background()
	part := from.pack("ann", from.file("Notes.txt", "text/plain", "words", "root"))
	to.do("bob", "GET", Root+"about?fields=user", "")
	place := to.folder("Received", "")
	bringing := bringin.Bringing{ID: "slow", By: "bob", Part: bringin.Part{N: 1}, Open: opens(part), Place: place}
	if _, err := to.api.BringPart(ctx, bringing); !refusedWith(err, "BRING_NO_PLACE") {
		t.Errorf("into a folder they don't see: %v", err)
	}
	to.give(place, "writer")
	turn, err := to.api.BringPart(ctx, bringing)
	if err != nil || turn.End != nil {
		t.Fatalf("its first turn: %+v (%v)", turn, err)
	}
	bringing.State = turn.State
	to.give(place, "reader")
	if _, err := to.api.BringPart(ctx, bringing); !refusedWith(err, "BRING_NO_PLACE") {
		t.Errorf("into a folder they may only read by now: %v", err)
	}
	to.give(place, "writer")
	if _, err := to.api.store.DB().ExecContext(ctx, `DELETE FROM contents`); err != nil {
		t.Fatal(err)
	}
	to.bring(bringing, func() {})
	if said := fmt.Sprint(to.names("bob", place)); said != "[Notes.txt]" {
		t.Errorf("the folder has %s", said)
	}
}

// The places offered are those the person may add to, and no other.
func TestWhereAPartMayGo(t *testing.T) {
	w := newLinkWorld(t)
	w.do("bob", "GET", Root+"about?fields=user", "")
	shared := w.do("bob", "POST", Root+"drives?requestId=one", `{"name":"Club"}`)["id"].(string)
	theirs, given, read := w.folder("Annex", ""), w.folder("Received", ""), w.folder("Read only", "")
	w.give(given, "writer")
	w.give(read, "reader")
	inner := w.do("bob", "POST", Root+"files?supportsAllDrives=true", `{"name":"Archive","mimeType":"`+FolderType+`","parents":["`+shared+`"]}`)["id"].(string)
	for words, wanted := range map[string]string{"": "Archive (Club), Club, My Drive, Received", "rec": "Received", "arch": "Archive (Club)", "clu": "Club", "Annex": ""} {
		places, err := w.api.BringPlaces(context.Background(), linkPeople["bob"], bringin.KindFiles, words)
		if err != nil {
			t.Fatal(err)
		}
		if words == "" && places[0].Name != "My Drive" {
			t.Errorf("the likeliest is %s", places[0].Name)
		}
		names := []string{}
		for _, place := range places {
			if place.ID == theirs || place.ID == read {
				t.Errorf("%s is offered", place.Name)
			}
			if names = append(names, place.Name); place.ID == inner {
				names[len(names)-1] += " (" + place.Within + ")"
			}
		}
		slices.Sort(names)
		if said := strings.Join(names, ", "); said != wanted {
			t.Errorf("by %q: %s, not %s", words, said, wanted)
		}
	}
}
