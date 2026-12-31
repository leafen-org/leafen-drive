package v3

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
	"testing"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/directory"
)

// officeFile is an archive as an office document is written, of its parts.
func officeFile(t *testing.T, parts ...[2]string) string {
	t.Helper()
	made := bytes.Buffer{}
	archive := zip.NewWriter(&made)
	for _, part := range parts {
		into, err := archive.Create(part[0])
		if err == nil {
			_, err = io.WriteString(into, part[1])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return made.String()
}

const (
	madeTypes = `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`
	madeCore  = `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:creator>Synthetic Maker</dc:creator><cp:lastModifiedBy>Synthetic Maker</cp:lastModifiedBy></cp:coreProperties>`
)

// wordForm is a Word document with its maker's name in it, on a change too.
func wordForm(t *testing.T) string {
	t.Helper()
	return officeFile(t, [2]string{"[Content_Types].xml", madeTypes + `<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		[2]string{"word/document.xml", `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:ins w:id="1" w:author="Synthetic Maker"><w:r><w:t>words of the form</w:t></w:r></w:ins></w:p></w:body></w:document>`},
		[2]string{"docProps/core.xml", madeCore})
}

// A link that gives what a folder is now asks how it stands each time. Each
// thing done to it here is packed again: other bytes with the mark they had
// would go on giving what was there before, and less with the reach it had
// would go on giving what was closed.
func TestHowAFolderStands(t *testing.T) {
	w := newLinkWorld(t)
	w.do("bob", "GET", Root+"about?fields=user", "")
	language := "ko"
	w.api.checks.Language = func(context.Context, string) (string, error) { return language, nil }
	kit := w.folder("Kit", "")
	forms := w.folder("Forms", kit)
	notes := w.file("Notes.txt", "text/plain", "first words", kit)
	plan := w.file("Plan.txt", "text/plain", "a plan", forms)
	w.file("Form.docx", wordType, wordForm(t), kit)
	thing := bringin.Thing{Kind: bringin.KindFiles, ID: kit}
	stands := func(who string) bringin.Standing {
		t.Helper()
		standing, err := w.api.BringStands(context.Background(), linkPeople[who], thing)
		if err != nil || standing.Public || standing.Reach == "" || standing.Mark == "" {
			t.Fatalf("it stands as %+v: %v", standing, err)
		}
		return standing
	}
	upload := func(words string) {
		w.ask("ann", "PATCH", UploadAlias+"files/"+notes+"?uploadType=media", "text/plain", words)
	}
	patch := func(id, change string) func() {
		return func() { w.do("ann", "PATCH", Root+"files/"+id, change) }
	}
	current := func() string {
		return w.do("ann", "GET", Root+"files/"+notes+"?fields=headRevisionId", "")["headRevisionId"].(string)
	}
	original := stands("ann")
	was, bytesWere := original, sha256.Sum256(w.pack("ann", kit))
	for _, step := range []struct {
		name string
		do   func()
		// less says less goes than before, and same that nothing of it is another.
		less, same bool
	}{
		{name: "nothing", do: func() {}, same: true},
		{name: "a comment", do: func() {
			w.do("ann", "POST", Root+"files/"+notes+"/comments?fields=id", `{"content":"said of it"}`)
		}, same: true},
		{name: "someone given it", do: func() { w.give(kit, "reader") }, same: true},
		{name: "other words", do: func() { upload("second words") }},
		{name: "another name", do: patch(notes, `{"name":"Notes of ours.txt"}`)},
		{name: "one more", do: func() { w.file("More.txt", "text/plain", "more", kit) }},
		{name: "moved within it", do: func() {
			w.do("ann", "PATCH", Root+"files/"+notes+"?addParents="+forms+"&removeParents="+kit, `{}`)
		}},
		{name: "in the trash", do: patch(plan, `{"trashed":true}`), less: true},
		{name: "and back", do: patch(plan, `{"trashed":false}`)},
		{name: "a folder of its own access", do: patch(forms, `{"inheritedPermissionsDisabled":true}`), less: true},
		{name: "and as before", do: patch(forms, `{"inheritedPermissionsDisabled":false}`)},
		{name: "moved out of it", do: func() {
			w.do("ann", "PATCH", Root+"files/"+plan+"?addParents=root&removeParents="+forms, `{}`)
		}, less: true},
		{name: "another language to say who wrote in", do: func() { language = "en" }},
	} {
		step.do()
		now, bytesNow := stands("ann"), sha256.Sum256(w.pack("ann", kit))
		if bytesNow != bytesWere && now.Mark == was.Mark {
			t.Errorf("%s: other bytes go, and the mark says they don't", step.name)
		}
		if step.less && now.Reach == was.Reach {
			t.Errorf("%s: less goes, and the reach says it doesn't", step.name)
		}
		if now.Reach != was.Reach && now.Mark == was.Mark {
			t.Errorf("%s: the reach changes without the mark", step.name)
		}
		if step.same && now != was {
			t.Errorf("%s: it stands otherwise, though the same goes", step.name)
		}
		if step.name == "other words" && now.Reach != was.Reach {
			t.Error("words changed cut off whoever takes what they were shown")
		}
		was, bytesWere = now, bytesNow
	}

	// What was in a deleted version is in a file packed while it was the
	// current one: neither the version before it nor one after it brings the
	// reach back that file has.
	upload("words to take back")
	held := stands("ann")
	w.ask("ann", "DELETE", Root+"files/"+notes+"/revisions/"+current(), "", "")
	if now := stands("ann"); now.Reach == held.Reach || now.Mark == held.Mark {
		t.Error("a version was deleted, and it stands as with it")
	}
	upload("words after that")
	if now := stands("ann"); now.Reach == held.Reach {
		t.Error("a deleted version is given again once the file is changed")
	}
	again := w.api.unmade.begun
	w.api.unmade = versionsUnmade{}
	if now := stands("ann"); now.Reach == held.Reach || w.api.unmade.begun == again {
		t.Error("a drive begun again takes a deleted version as one that is there")
	}
}

// Whoever may not share a folder any more has nothing of it given.
func TestWhoseFolderStandsNoMore(t *testing.T) {
	w := newLinkWorld(t)
	w.do("bob", "GET", Root+"about?fields=user", "")
	kit := w.folder("Kit", "")
	notes := w.file("Notes.txt", "text/plain", "words", kit)
	plan := w.file("Plan.txt", "text/plain", "a plan", kit)
	own := w.file("Own.txt", "text/plain", "their own", "root")
	part := w.pack("ann", own)
	thing := bringin.Thing{Kind: bringin.KindFiles, ID: kit}
	stands := func(who string) (bringin.Standing, error) {
		return w.api.BringStands(context.Background(), linkPeople[who], thing)
	}
	w.give(kit, "writer")
	was, err := stands("bob")
	if err != nil {
		t.Fatal(err)
	}
	// Its owner keeps a file from being taken: by its editors too.
	w.do("ann", "PATCH", Root+"files/"+notes, `{"downloadRestrictions":{"itemDownloadRestriction":{"restrictedForReaders":true,"restrictedForWriters":true}}}`)
	now, err := stands("bob")
	if err != nil || now.Reach == was.Reach {
		t.Errorf("a file kept from being taken goes on: %v", err)
	}
	// The organization's data protection rules keep one from readers: the rest goes.
	was = now
	holding := func(file, state string) {
		for _, each := range []struct {
			change string
			of     []any
		}{
			{`INSERT INTO protection_rules (id, name, state, scope, action, does, created_time, updated_time)
				VALUES ('numbers', 'Numbers', ?1, '{}', '{}', ?2, '', '') ON CONFLICT DO UPDATE SET state = ?1`,
				[]any{state, int(ruleProtectedFromReaders)}},
			{`INSERT INTO protection_findings (file_id, rule_id, holds, time) VALUES (?, 'numbers', 1, '') ON CONFLICT DO NOTHING`, []any{file}},
		} {
			if _, err := w.api.store.DB().ExecContext(context.Background(), each.change, each.of...); err != nil {
				t.Fatal(err)
			}
		}
	}
	holding(plan, "ACTIVE")
	if now, err := stands("ann"); err != nil || now.Reach == was.Reach || bytes.Contains(w.pack("ann", kit), []byte("a plan")) {
		t.Errorf("a file the organization protects goes on: %v", err)
	}
	if _, err := w.api.BringStands(context.Background(), linkPeople["ann"], bringin.Thing{Kind: bringin.KindFiles, ID: plan}); !refusedWith(err, "TAKE_PROTECTED") {
		t.Errorf("that file alone: %v", err)
	}
	holding(plan, "INACTIVE")
	w.give(kit, "reader")
	if _, err := stands("bob"); !refusedWith(err, "TAKE_NOT_YOURS") {
		t.Errorf("one who only reads it by now: %v", err)
	}
	if _, err := w.shared.Set(context.Background(), w.top, externalSharing, directory.Values{"externalSharingMode": "DISALLOWED"}); err != nil {
		t.Fatal(err)
	}
	if _, err := stands("ann"); !refusedWith(err, "TAKE_KEPT") {
		t.Errorf("where the organization shares nothing outside by now: %v", err)
	}
	w.do("ann", "PATCH", Root+"files/"+kit, `{"trashed":true}`)
	if _, err := stands("ann"); !refusedWith(err, "TAKE_GONE") {
		t.Errorf("in the trash: %v", err)
	}
	// One the drive is turned off for shares nothing and brings nothing in.
	if _, err := w.shared.Set(context.Background(), w.top, serviceStatus, directory.Values{"serviceState": "DISABLED"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.api.BringStands(context.Background(), linkPeople["ann"], bringin.Thing{Kind: bringin.KindFiles, ID: own}); !refusedWith(err, "TAKE_CLOSED") {
		t.Errorf("the drive is off for them, and a link of theirs gives: %v", err)
	}
	if _, err := w.api.BringPart(context.Background(), bringin.Bringing{ID: "off", By: "ann", Part: bringin.Part{N: 1}, Open: opens(part)}); !refusedWith(err, "TAKE_CLOSED") {
		t.Errorf("the drive is off for them, and a part comes in: %v", err)
	}
	// Nobody comes to be one of the drive's people by a link of theirs.
	if _, err := stands("eve"); !refusedWith(err, "TAKE_CLOSED") {
		t.Errorf("someone who was never here: %v", err)
	}
}

// Someone taking by a link isn't its maker being here.
func TestALinkTakenIsNotItsMakerSeen(t *testing.T) {
	w := newLinkWorld(t)
	id := w.file("Notes.txt", "text/plain", "words", "root")
	seen := func() (day string) {
		if err := w.api.store.DB().QueryRowContext(context.Background(), `SELECT seen_day FROM members WHERE user_id = 'ann'`).Scan(&day); err != nil {
			t.Fatal(err)
		}
		return day
	}
	if _, err := w.api.store.DB().ExecContext(context.Background(), `UPDATE members SET seen_day = '2020-01-02'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.api.BringStands(context.Background(), linkPeople["ann"], bringin.Thing{ID: id}); err != nil {
		t.Fatal(err)
	}
	if w.pack("ann", id); seen() != "2020-01-02" {
		t.Errorf("they were here on %s", seen())
	}
}

// Who made a document stays behind, what is hidden in one is told of, and a
// file goes only as it is.
func TestWhatAFileSaysOfItsMakerStays(t *testing.T) {
	w := newLinkWorld(t)
	kit := w.folder("Kit", "")
	w.file("Form.docx", wordType, wordForm(t), kit)
	w.file("Budget.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", officeFile(t, [2]string{"[Content_Types].xml", madeTypes + `<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`},
		[2]string{"xl/workbook.xml", `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheets><sheet name="One" sheetId="1"/><sheet name="Two" sheetId="2" state="hidden"/></sheets></workbook>`},
		[2]string{"docProps/core.xml", madeCore}), kit)
	w.file("Guide.pdf", "application/pdf", "%PDF-1.4 synthetic", kit)
	w.file("Answers.docx", wordType, officeFile(t, [2]string{"[Content_Types].xml", madeTypes + `<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		[2]string{"word/document.xml", `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:rPr><w:vanish/></w:rPr><w:t>the answers</w:t></w:r></w:p></w:body></w:document>`}), kit)
	w.file("Deck.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", officeFile(t, [2]string{"[Content_Types].xml", madeTypes + `<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`},
		[2]string{"ppt/slides/slide1.xml", `<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`},
		[2]string{"ppt/slides/slide2.xml", `<?xml version="1.0"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" show="0"/>`}), kit)
	thing := bringin.Thing{Kind: bringin.KindFiles, ID: kit}
	offer, err := w.api.BringOffer(context.Background(), linkPeople["ann"], thing, false, false)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, count := range offer.Goes.Counts {
		counts[count.Of] = count.N
	}
	if counts["files"] != 5 || counts["hiddenSheets"] != 1 || counts["hiddenSlides"] != 1 || counts["hiddenWords"] != 1 || counts["namedFiles"] != 1 {
		t.Errorf("the offer says %v", counts)
	}
	part := w.pack("ann", kit)
	if !bytes.Equal(part, w.pack("ann", kit)) {
		t.Error("the same goes as other bytes")
	}
	read, err := readBringPart(partBytes{bytes.NewReader(part)})
	if err != nil {
		t.Fatal(err)
	}
	for index, item := range read.items {
		if !strings.HasSuffix(item.Name, "x") {
			continue
		}
		archive, err := zip.NewReader(read.bytes(index+1), item.Bytes)
		if err != nil {
			t.Fatalf("%s: %v", item.Name, err)
		}
		whole := ""
		for _, entry := range archive.File {
			opened, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			words, _ := io.ReadAll(opened)
			whole += string(words)
		}
		if strings.Contains(whole, "Synthetic Maker") || item.Name == "Form.docx" && !strings.Contains(whole, "words of the form") {
			t.Errorf("%s goes as %s", item.Name, whole)
		}
	}
	if _, err := w.api.BringOffer(context.Background(), linkPeople["ann"], thing, false, true); !refusedWith(err, "TAKE_NOT_YOURS") {
		t.Errorf("offered as the web sees it: %v", err)
	}
	if _, err := w.api.BringPack(context.Background(), bringin.Packing{By: linkPeople["ann"], Thing: thing, Public: true, Out: io.Discard}); !refusedWith(err, "TAKE_NOT_YOURS") {
		t.Errorf("packed as the web sees it: %v", err)
	}
}

// A name that hides what a file is comes in without what hides it.
func TestAHiddenEndingIsSeen(t *testing.T) {
	for name, shown := range map[string]string{"photo\u202egnp.exe": "photognp.exe", "kit/setup.exe": "kit_setup.exe", "setup.exe. ": "setup.exe"} {
		from, to := newLinkWorld(t), newLinkWorld(t)
		// What it is packed as holding is what it is found to hold (pack), its name too: by that someone's choice of it is known again.
		part := from.pack("ann", from.file(name, "application/octet-stream", "words", "root"))
		to.do("bob", "GET", Root+"about?fields=user", "")
		bringing := bringin.Bringing{ID: "hidden", By: "bob", Part: bringin.Part{N: 1}, Open: opens(part)}
		brought, _ := to.bring(bringing, func() {})
		if len(brought.LeftOut) != 1 || brought.LeftOut[0].Name != shown {
			t.Errorf("%q left out: %+v", name, brought.LeftOut)
		}
		bringing.ID, bringing.Take = "chosen", []string{"1"}
		if to.bring(bringing, func() {}); len(to.names("bob", "root")) != 1 || to.names("bob", "root")[0] != shown {
			t.Errorf("%q: My Drive has %q", name, to.names("bob", "root"))
		}
	}
}

// What a file has in it is its sharer's to give, someone's address too; what
// the drive writes of it is held to what may not leave the server.
func TestAnAddressInAFileGoes(t *testing.T) {
	w := newLinkWorld(t)
	kit := w.folder("Kit", "")
	list := w.file("Contacts.txt", "text/plain", "call bob@synthetic.test", kit)
	w.file("Plan.txt", "text/plain", "a plan", kit)
	private := bringin.NewPrivate()
	private.Add(bringin.PrivateEmail, "bob@synthetic.test")
	pack := func() (int, error) {
		out := bytes.Buffer{}
		_, err := w.api.BringPack(context.Background(), bringin.Packing{By: linkPeople["ann"], Thing: bringin.Thing{Kind: bringin.KindFiles, ID: kit}, Out: private.Watch(&out, "Kit")})
		if err == nil {
			_, err = readBringPart(partBytes{bytes.NewReader(out.Bytes())})
		}
		return bytes.Count(out.Bytes(), []byte("bob@synthetic.test")), err
	}
	if times, err := pack(); err != nil || times != 1 {
		t.Errorf("an address in a file goes %d times: %v", times, err)
	}
	w.do("ann", "PATCH", Root+"files/"+list, `{"name":"bob@synthetic.test.txt"}`)
	if _, err := pack(); !errors.Is(err, bringin.ErrLeaves) {
		t.Errorf("an address in a name the drive writes goes: %v", err)
	}
}
