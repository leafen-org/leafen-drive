package v3

import (
	"context"
	"database/sql"
	"errors"
)

// openRequests is, in SQL, a notice n that asks its person for an answer
// still open: to a request for access, for an approval, for a template to be
// judged, for a signature.
const openRequests = `(n.kind = 'accessRequest' AND n.ref_id IN (SELECT id FROM access_proposals WHERE resolved_time IS NULL)
	OR n.kind = 'approvalRequest' AND n.ref_id IN (SELECT id FROM approvals WHERE status = 'IN_PROGRESS')
	OR n.kind = 'templateRequest' AND n.file_id IN (SELECT file_id FROM templates WHERE status = 'PENDING')
	OR n.kind = 'signatureRequest' AND EXISTS (SELECT 1 FROM signature_signers s JOIN signature_requests q ON q.file_id = s.file_id
		WHERE s.file_id = n.file_id AND q.status = 'PENDING' AND s.user_id = n.user_id AND s.status = 'PENDING'))`

// inboxNotice is a notice as the Activity page lists it.
type inboxNotice struct {
	id, kind, fileID, role, subject, message, when, name, email string
	ref, actor                                                  sql.NullString
	// alone says a share its sharer told them of comes by no mail: this
	// page is where they are told.
	alone bool
}

// inboxNotices is a person's notices that where says, newest first, at most
// limit of them (-1: all); mailed is whether mail reaches them (mailsTo).
func (api *API) inboxNotices(ctx context.Context, person member, mailed bool, where string, limit int, args ...any) ([]inboxNotice, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT n.id, n.kind, n.file_id, n.role, n.subject, n.message, n.ref_id, n.created_time, n.actor_id,
		COALESCE(m.display_name, ''), COALESCE(m.email_address, ''),
		n.kind = 'share' AND NOT `+mailTells+` AND EXISTS (SELECT 1 FROM notifications l WHERE l.file_id = n.file_id AND l.user_id = n.user_id AND l.kind = 'share' AND l.queued <> ?)
		FROM notifications n LEFT JOIN members m ON m.user_id = n.actor_id LEFT JOIN user_settings s ON s.user_id = n.user_id
		WHERE n.user_id = ? AND `+where+` ORDER BY n.created_time DESC, n.id DESC LIMIT ?`, append(append([]any{mailed, noticeKept, person.UserID}, args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []inboxNotice
	for rows.Next() {
		var r inboxNotice
		if err := rows.Scan(&r.id, &r.kind, &r.fileID, &r.role, &r.subject, &r.message, &r.ref, &r.when, &r.actor, &r.name, &r.email, &r.alone); err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, rows.Err()
}

// inboxShows is the item a notice is about and the person's role on it, ""
// where they may not see it; no item for a notice the Activity page doesn't
// list. unnamed says they may not be told the item's name either.
func (api *API) inboxShows(ctx context.Context, person member, r inboxNotice) (item *file, role string, unnamed bool, err error) {
	db := api.store.DB()
	item, role, err = api.find(ctx, db, person, r.fileID, "reader")
	shut := errors.Is(err, errNotFound) || errors.Is(err, errInsufficient)
	if shut && (r.kind == "letter" || r.kind == "approvalRequest" || r.kind == "accessDenied") {
		// Someone named this item to them, as the notice's mail does: its
		// name, and where to ask for access. One they asked to open and may
		// not has told them no name, nor does its refusal (notify.go).
		item, err = loadFile(ctx, db, person, r.fileID)
		unnamed = r.kind == "accessDenied"
		shut = errors.Is(err, sql.ErrNoRows)
	}
	if shut {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	if item.SpamSince.Valid || role == "" && item.Trashed {
		return nil, "", false, nil
	}
	// The page holds files, and what asks something of the person: a folder
	// shared with them, a shared drive they joined among them, is in Shared
	// with me alone, unless it came with words to them, which are read here
	// and nowhere else, or is theirs now, or its sharer told them of it and no
	// mail did; a comment naming someone who can only view asks
	// nothing of them there, though one they asked to be told of is told.
	if r.kind == "share" && r.role != "owner" && r.message == "" && !r.alone && item.MimeType == FolderType ||
		r.kind == "comment" && r.role != "commented" && !atLeast(role, "commenter") {
		return nil, "", false, nil
	}
	return item, role, unnamed, nil
}
