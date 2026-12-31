package v3

import (
	"net/http"
	"strconv"
	"strings"
)

// inbox answers inbox.list, Leafen's inbox resource for the Activity page
// (contracts/drive-inbox-wire.json): what still asks the person's
// attention, newest first, in pages. The first page starts with every
// request still open — for access to their items, for their approval —
// however old; then the other notices, each page taking the next ones after
// the last it gave (pageToken), as many as fill it once those about items
// the person can no longer see are left out.
func (api *API) inbox(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	db := api.store.DB()
	values := request.URL.Query()
	size := 100
	if text := values.Get("pageSize"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 200 {
			writeInvalid(response, "Invalid value for pageSize.")
			return
		}
		size = parsed
	}
	afterTime, afterID, paged := strings.Cut(values.Get("pageToken"), "|")
	if values.Get("pageToken") != "" && (!paged || afterTime == "" || afterID == "") {
		writeInvalid(response, "Invalid pageToken.")
		return
	}
	mailed, err := api.mailsTo(ctx, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	read := func(where string, limit int, args ...any) ([]inboxNotice, error) {
		return api.inboxNotices(ctx, person, mailed, where, limit, args...)
	}
	items, held := []inboxItemWire{}, api.rolesOf(db, person)
	add := func(r inboxNotice) error {
		item, role, unnamed, err := api.inboxShows(ctx, person, r)
		if err != nil || item == nil {
			return err
		}
		named := item.named()
		if unnamed {
			named.Name, named.MimeType = "", ""
		}
		var file any = named
		if role != "" {
			if file, err = api.resourceOf(ctx, person, item, role, held); err != nil {
				return err
			}
		}
		one := inboxItemWire{ID: r.id, Kind: r.kind, RefID: r.ref.String, Role: r.role, Subject: r.subject, Message: r.message, Time: r.when,
			Actor: user(r.actor.String, r.name, r.email, person), File: file}
		if r.kind == "restore" {
			one.Message, one.Restored = "", restoredOf(r.message)
		}
		if r.kind == "accessRequest" {
			if proposal, err := api.loadProposal(ctx, db, r.ref.String); err == nil {
				one.For = proposal.forWhom()
			}
		}
		items = append(items, one)
		return nil
	}
	if !paged {
		open, err := read(openRequests, -1)
		if err == nil {
			for _, r := range open {
				if err = add(r); err != nil {
					break
				}
			}
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
	}
	// The other notices, after the page token's, read a batch at a time until the page is full.
	var answer inboxWire
	for filled := 0; filled < size; {
		// A letter's copy to its writer is mail alone (letters.go): the page
		// doesn't list it. What asks nothing of the person is listed only where
		// no mail tells them of it (mailTells): a request of theirs turned down
		// without a word, a comment they are only told of, as an item's owner is
		// of all on it, and that a file was edited (edit_notices.go), once for
		// all of one person's edits in a row, by the latest.
		// Of comments, those still open. An item shared
		// with them is listed once, by the latest share: shared again, or after
		// it was taken back, it doesn't show twice. What someone wrote to them
		// as they shared, or turned a request down, is always listed, once
		// though it came by a group of theirs as well: a server may send no
		// mail, and a person may take none, and then this page is the one place
		// it reaches them.
		batch, err := read(`n.kind NOT IN ('accessRequest', 'approvalRequest', 'templateRequest', 'signatureRequest', 'signatureReminder')
			AND NOT ((n.kind = 'accessDenied' AND n.message = '' OR n.kind = 'comment' AND n.role = 'commented' OR n.kind = 'edit') AND `+mailTells+`)
			AND (n.kind <> 'letter' OR n.actor_id IS NOT NULL)
			AND (n.kind <> 'comment' OR n.ref_id IN (SELECT id FROM comments WHERE resolved = 0 AND deleted = 0))
			AND (n.kind <> 'edit' OR n.actor_id IS NOT (SELECT l.actor_id FROM notifications l WHERE l.file_id = n.file_id AND l.user_id = n.user_id AND l.kind = 'edit'
				AND (l.created_time > n.created_time OR l.created_time = n.created_time AND l.id > n.id) ORDER BY l.created_time, l.id LIMIT 1))
			AND (n.kind <> 'share' OR NOT EXISTS (SELECT 1 FROM notifications l WHERE l.file_id = n.file_id AND l.user_id = n.user_id AND l.kind = 'share'
				AND (n.message = '' OR l.message = n.message AND l.actor_id = n.actor_id)
				AND (l.created_time > n.created_time OR l.created_time = n.created_time AND l.id > n.id)))
			AND (? = '' OR n.created_time < ? OR n.created_time = ? AND n.id < ?)`, size-filled+1,
			mailed, afterTime, afterTime, afterTime, afterID)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		more := len(batch) > size-filled
		if more {
			batch = batch[:size-filled]
		}
		for _, r := range batch {
			before := len(items)
			if err := add(r); err != nil {
				writeBackendError(response, err)
				return
			}
			filled += len(items) - before
			afterTime, afterID = r.when, r.id
		}
		if !more {
			break
		}
		if filled >= size {
			answer.NextPageToken = afterTime + "|" + afterID
		}
	}
	answer.Items = items
	writeJSON(response, http.StatusOK, written(answer))
}
