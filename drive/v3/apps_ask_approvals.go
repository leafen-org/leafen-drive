package v3

import (
	"net/http"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// What a key's person and an app's are asked of the steps of an approval.

var askApprovals = map[string]meant.Line{"approve": meant.DriveApprovalApprove, "decline": meant.DriveApprovalDecline, "cancel": meant.DriveApprovalCancel,
	"comment": meant.DriveApprovalComment, "reassign": meant.DriveApprovalReassign}

// answersApproval asks of a step of an approval, with everyone it is asked of
// from then on, each told whole and none left out, and whoever from outside
// hears of it as one it was asked of, or by, before.
func (asking *asking) answersApproval(request *http.Request) error {
	item, _, err := asking.file(request)
	if err != nil {
		return err
	}
	ctx := request.Context()
	id, method, _ := strings.Cut(request.PathValue("approvalId"), ":")
	does, known := askApprovals[method]
	if !known {
		does = meant.DriveApprovalAnswer
	}
	asking.title(does, item.Name)
	heard := map[string]bool{asking.person.UserID: true}
	says := func(person, email string, all bool) error {
		name, outside, err := asking.who(ctx, permission{kind: "user", userID: person, email: email})
		if err != nil || person != "" && heard[person] || !all && !outside {
			return err
		}
		heard[person] = true
		asking.more(meant.Only(name))
		if outside {
			asking.more(meant.DriveOutside)
		}
		return nil
	}
	if method == "reassign" {
		wanted, err := body[approvalStartWire](request)
		if err != nil {
			return err
		}
		for _, named := range wanted.asked() {
			person, _, err := asking.api.personFor(ctx, asking.person, named)
			if err == nil {
				err = says(person, named, true)
			}
			if err != nil {
				return err
			}
		}
	}
	people, err := idsOf(ctx, asking.api.store.DB(), `SELECT a.initiator_id FROM approvals a WHERE a.file_id = ? AND a.id = ?
		UNION SELECT r.reviewer_id FROM approval_reviewers r JOIN approvals a ON a.id = r.approval_id WHERE a.file_id = ? AND a.id = ?`, item.ID, id, item.ID, id)
	if err != nil {
		return err
	}
	for _, person := range people {
		if err := says(person, "", false); err != nil {
			return err
		}
	}
	return nil
}
