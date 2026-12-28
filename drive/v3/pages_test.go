package v3

import (
	"context"
	"testing"

	"leafen.org/leafen/internal/account"
)

// Every address the drive gives for others to open an item by is the item's
// one page: an office file's in its editor while the server has the office,
// and the drive's own page of it else — for its API, for what tells people of
// it, for whoever is invited to it. What the office shows nothing of, a
// request or an approval, and whoever has no sign-in, go to the drive's page.
func TestWhereItemsOpen(t *testing.T) {
	w := newLinkWorld(t)
	ctx := context.Background()
	office := true
	w.api.UseOffice(func(context.Context) bool { return office })
	w.api.checks.InviteAddress = func(_ context.Context, invitation account.AddressInvitation) (string, error) {
		return invitation.Next, nil
	}
	w.do("bob", "GET", Root+"about?fields=user", "")
	plans := w.folder("Plans", "")
	const word = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	for _, one := range []struct{ name, mimeType, editor string }{
		{"Plan.docx", word, "document"},
		{"Budget.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "spreadsheets"},
		{"Deck.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", "presentation"},
		{"Report.hwpx", "application/hwp+zip", "hwp"},
		{"Report.hwp", "application/x-hwp", "hwp"},
		{"Notes.txt", "text/plain", ""},
		{"Photo.png", "image/png", ""},
	} {
		id := w.file(one.name, one.mimeType, "synthetic", plans)
		w.do("ann", "POST", Root+"files/"+id+"/permissions", `{"type":"domain","role":"reader"}`)
		invited := w.do("ann", "POST", Root+"files/"+id+"/permissions?sendNotificationEmail=false", `{"type":"user","role":"writer","emailAddress":"new@elsewhere.test"}`)["id"].(string)
		preview := "/drive/file/d/" + id + "/view"
		for _, office = range []bool{true, false} {
			page := preview
			if one.editor != "" && office {
				page = "/office/" + one.editor + "/d/" + id + "/edit"
			}
			if told := w.do("bob", "GET", Root+"files/"+id+"?fields=webViewLink", "")["webViewLink"]; told != page {
				t.Errorf("%s, the office on %v: its link is %v, not %s", one.name, office, told, page)
			}
			if leads := w.do("ann", "POST", Root+"files/"+id+"/permissions/"+invited+"/invitation", "")["link"]; leads != page {
				t.Errorf("%s, the office on %v: an invitation leads to %v, not %s", one.name, office, leads, page)
			}
			for kind, wanted := range map[string]string{"share": page, "edit": page, "letter": page, "approvalRequest": preview, "accessDenied": preview} {
				notice := notice{id: NewID(), user: "bob", kind: kind, file: id, actor: "ann", role: "writer"}
				if err := tell(ctx, w.api.store.DB(), notice); err != nil {
					t.Fatal(err)
				}
				if read, goes, err := w.api.readNotice(ctx, notice.id); err != nil || !goes || read.link != wanted {
					t.Errorf("%s, the office on %v: a %s leads to %q (%v, %v), not %s", one.name, office, kind, read.link, goes, err, wanted)
				}
			}
		}
	}
	if w.do("ann", "GET", Root+"files/"+plans+"?fields=webViewLink", "")["webViewLink"] != "/drive/folders/"+plans {
		t.Error("a folder's link isn't its list")
	}
}
