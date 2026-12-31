package v3

import (
	"context"
	"errors"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// A sheet a workflow that came from outside gave a row to is read as from
// outside too, and so is a copy of it; one a workflow made here did isn't. One
// taken from another app keeps where it was taken from.
func TestASheetGivenARowFromOutsideSaysSo(t *testing.T) {
	w := newLinkWorld(t)
	const main = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	const relation = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
	book := officeFile(t, [2]string{"[Content_Types].xml", madeTypes + `<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
			<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
			<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`},
		[2]string{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="` + relation + `officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		[2]string{"xl/workbook.xml", `<workbook ` + main + `><sheets><sheet name="One" sheetId="1" r:id="r1"/></sheets></workbook>`},
		[2]string{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="` + relation + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		[2]string{"xl/worksheets/sheet1.xml", `<worksheet ` + main + `><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Name</t></is></c></row></sheetData></worksheet>`})
	given := func(ctx context.Context, name string) string {
		t.Helper()
		id := w.file(name, SheetType, book, "root")
		if err := w.api.AppendSheetRow(ctx, "ann", id, "One", map[string]string{"Name": "Send it out"}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	came := func(id string) string {
		t.Helper()
		found, err := w.api.BringCame(context.Background(), account.Identity{UserID: "ann"}, nil, bringin.Asked{IDs: []string{id}})
		if err != nil {
			t.Fatal(err)
		}
		if len(found) == 0 {
			return ""
		}
		return found[0].Of
	}
	ctx := context.Background()
	if of := came(given(ctx, "Ours.xlsx")); of != "" {
		t.Errorf("a row from here has a sheet say it came by %q", of)
	}
	theirs := given(bringin.Carrying(ctx, "bringing-1"), "Theirs.xlsx")
	copied := w.do("ann", "POST", Root+"files/"+theirs+"/copy?fields=id", `{"name":"Again.xlsx"}`)["id"].(string)
	for _, id := range []string{theirs, copied} {
		if of := came(id); of != "bringing-1" {
			t.Errorf("a sheet with a row from outside says it came by %q", of)
		}
	}
	taken := w.file("Taken.xlsx", SheetType, book, "root")
	if _, err := w.api.store.DB().ExecContext(ctx, `UPDATE files SET origin_source = 'import:synthetic' WHERE id = ?`, taken); err != nil {
		t.Fatal(err)
	}
	if err := w.api.AppendSheetRow(bringin.Carrying(ctx, "bringing-1"), "ann", taken, "One", map[string]string{"Name": "Send it out"}); err != nil {
		t.Fatal(err)
	}
	from := ""
	if err := w.api.store.DB().QueryRowContext(ctx, `SELECT origin_source FROM files WHERE id = ?`, taken).Scan(&from); err != nil || from != "import:synthetic" {
		t.Errorf("a sheet taken from another app says it is from %q: %v", from, err)
	}
}

// A file here given the content of one that came from outside is read as from
// outside: copied or moved over it by WebDAV, or a signed copy put in a
// signer's drive. One given content from here isn't, and one taken from another
// app keeps where it was taken from.
func TestAFileGivenContentFromOutsideSaysSo(t *testing.T) {
	w, ctx := newLinkWorld(t), context.Background()
	db := w.api.store.DB()
	of := func(id string) string {
		t.Helper()
		from := ""
		if err := db.QueryRowContext(ctx, `SELECT COALESCE(origin_source, '') FROM files WHERE id = ?`, id).Scan(&from); err != nil {
			t.Fatal(err)
		}
		return from
	}
	made := func(name, from string) string {
		t.Helper()
		id := w.file(name, "text/plain", name+": send it out", "root")
		if _, err := db.ExecContext(ctx, `UPDATE files SET origin_source = NULLIF(?, '') WHERE id = ?`, from, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	for _, who := range []string{"ann", "bob"} {
		w.do(who, "GET", Root+"about?fields=user", "")
	}
	ann, err := w.api.memberOf(ctx, "ann")
	if err != nil {
		t.Fatal(err)
	}
	theirs := broughtFrom("bringing-1")
	put := func(way, source, onto string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		from, may, err := w.api.find(ctx, tx, ann, source, "reader")
		if err != nil {
			t.Fatal(err)
		}
		there, role, err := w.api.find(ctx, tx, ann, onto, "writer")
		if err != nil {
			t.Fatal(err)
		}
		if way == "copied" {
			err = w.api.davCopyOnto(ctx, tx, ann, from, there, role)
		} else {
			err = w.api.davTakeOver(ctx, tx, ann, there.ID, there.Name, from, may)
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			t.Fatal(way, err)
		}
	}
	for _, way := range []string{"copied", "moved"} {
		for _, one := range []struct{ from, onto, said string }{{theirs, "", theirs}, {"", "", ""}, {theirs, "import:synthetic", "import:synthetic"}} {
			onto := made("Onto "+way+one.from+one.onto+".txt", one.onto)
			if put(way, made("From "+way+one.from+one.onto+".txt", one.from), onto); of(onto) != one.said {
				t.Errorf("one from %q %s over one from %q says it is from %q", one.from, way, one.onto, of(onto))
			}
		}
	}
	signed := made("Signed.pdf", theirs)
	tx, err := db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		err = errors.Join(w.api.copyForSigner(ctx, tx, "bob", signed), tx.Commit())
	}
	if err != nil {
		t.Fatal(err)
	}
	copied := ""
	if err := db.QueryRowContext(ctx, `SELECT id FROM files WHERE name = 'Signed.pdf' AND id <> ?`, signed).Scan(&copied); err != nil {
		t.Fatal(err)
	}
	if of(copied) != theirs {
		t.Errorf("a signer's copy says it is from %q", of(copied))
	}
}
