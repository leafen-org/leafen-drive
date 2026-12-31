package v3

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Comments are beside a file, not in it, so none of its versions has them: an
// export of a matter has them in a list of its own, each with its thread, and
// those deleted or changed as they were where something keeps the file, as it
// keeps the versions put aside (vault_comments).

// keepWords puts aside what a comment, or a reply to it, says as someone is
// about to change or delete it, in that write, where a legal hold or a
// retention rule keeps the file.
func (api *API) keepWords(ctx context.Context, tx *sql.Tx, person member, fileID, commentID, replyID string, deleted bool) error {
	deciding, err := api.keeper(ctx, tx)
	if err != nil || deciding == nil {
		return err
	}
	now := time.Now()
	if until, _, err := deciding.untilOf(ctx, fileID); err != nil || !until.After(now) {
		return err
	}
	words := `SELECT ?1, id, '', author_id, content, modified_time, ?4, ?5, ?6 FROM comments WHERE id = ?2 AND file_id = ?1 AND ?3 = ''`
	if replyID != "" {
		words = `SELECT ?1, comment_id, id, author_id, content, modified_time, ?4, ?5, ?6 FROM comment_replies WHERE comment_id = ?2 AND id = ?3`
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO vault_comments (file_id, comment_id, reply_id, author_id, content, written_time, ended_by, ended_time, deleted) `+words,
		fileID, commentID, replyID, person.UserID, now.UTC().Format(timeLayout), deleted)
	return err
}

// exportedSaid is what a comment or a reply said until someone changed or
// deleted it.
type exportedSaid struct {
	Content string `json:"content"`
	By      string `json:"by,omitempty"`
	Until   string `json:"until"`
}

// exportedWords are a comment's or a reply's words in an export.
type exportedWords struct {
	ID         string         `json:"id"`
	Author     string         `json:"author"`
	Created    string         `json:"createdTime"`
	Modified   string         `json:"modifiedTime"`
	Content    string         `json:"content"`
	Action     string         `json:"action,omitempty"`
	SaidBefore []exportedSaid `json:"saidBefore,omitempty"`
	Deleted    string         `json:"deletedTime,omitempty"`
	DeletedBy  string         `json:"deletedBy,omitempty"`
}

type exportedComment struct {
	exportedWords
	Quoted   string          `json:"quoted,omitempty"`
	Anchor   string          `json:"anchor,omitempty"`
	Resolved bool            `json:"resolved,omitempty"`
	Replies  []exportedWords `json:"replies,omitempty"`
}

// exportedComments are what was said of a file until a time ("" for now), the
// oldest first: a thread with its replies. One deleted is there where its
// words were put aside; with none there is nothing to tell of it.
func exportedComments(ctx context.Context, q querier, id, before string) ([]exportedComment, error) {
	type line struct {
		comment, reply, by string
		said               exportedSaid
		deleted            bool
	}
	kept := map[[2]string][]line{}
	rows, err := q.QueryContext(ctx, `SELECT v.comment_id, v.reply_id, v.content, `+personNamed("v.ended_by")+`, v.ended_time, v.deleted
		FROM vault_comments v WHERE v.file_id = ? ORDER BY v.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		one := line{}
		if err := rows.Scan(&one.comment, &one.reply, &one.said.Content, &one.said.By, &one.said.Until, &one.deleted); err != nil {
			return nil, err
		}
		kept[[2]string{one.comment, one.reply}] = append(kept[[2]string{one.comment, one.reply}], one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// ended puts what was put aside in the words, and says whether they can
	// be told: a deleted one's only from there.
	ended := func(words *exportedWords, comment, reply string, deleted bool) bool {
		told := !deleted
		if deleted {
			words.Content = ""
		}
		for _, one := range kept[[2]string{comment, reply}] {
			if one.deleted {
				words.Content, words.Deleted, words.DeletedBy, told = one.said.Content, one.said.Until, one.said.By, true
				continue
			}
			words.SaidBefore = append(words.SaidBefore, one.said)
		}
		return told || len(words.SaidBefore) > 0
	}
	comments, at := []exportedComment{}, map[string]int{}
	if rows, err = q.QueryContext(ctx, `SELECT c.id, `+personNamed("c.author_id")+`, c.created_time, c.modified_time, c.content, COALESCE(c.quoted_value, ''), COALESCE(c.anchor, ''), c.resolved, c.deleted
		FROM (SELECT id, file_id, author_id, created_time, modified_time, content, quoted_value, anchor, resolved, deleted FROM comments
			UNION ALL SELECT id, file_id, author_id, created_time, modified_time, content, quoted_value, anchor, resolved, deleted FROM purged_comments
				WHERE file_id NOT IN (SELECT id FROM files)) c
		WHERE c.file_id = ?1 AND (?2 = '' OR c.created_time < ?2) ORDER BY c.created_time, c.id`, id, before); err != nil {
		return nil, err
	}
	defer rows.Close()
	gone := map[string]bool{}
	for rows.Next() {
		one, deleted := exportedComment{}, false
		if err := rows.Scan(&one.ID, &one.Author, &one.Created, &one.Modified, &one.Content, &one.Quoted, &one.Anchor, &one.Resolved, &deleted); err != nil {
			return nil, err
		}
		gone[one.ID] = !ended(&one.exportedWords, one.ID, "", deleted)
		at[one.ID] = len(comments)
		comments = append(comments, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(comments) == 0 {
		return nil, err
	}
	if rows, err = q.QueryContext(ctx, `SELECT r.id, r.comment_id, `+personNamed("r.author_id")+`, r.created_time, r.modified_time, r.content, r.action, r.deleted
		FROM (SELECT id, comment_id, author_id, created_time, modified_time, content, action, deleted FROM comment_replies
				WHERE comment_id IN (SELECT id FROM comments WHERE file_id = ?1)
			UNION ALL SELECT id, comment_id, author_id, created_time, modified_time, content, action, deleted FROM purged_comment_replies
				WHERE comment_id IN (SELECT id FROM purged_comments WHERE file_id = ?1 AND file_id NOT IN (SELECT id FROM files))) r
		WHERE ?2 = '' OR r.created_time < ?2 ORDER BY r.created_time, r.id`, id, before); err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		one, comment, deleted := exportedWords{}, "", false
		if err := rows.Scan(&one.ID, &comment, &one.Author, &one.Created, &one.Modified, &one.Content, &one.Action, &deleted); err != nil {
			return nil, err
		}
		if place, there := at[comment]; there && ended(&one, comment, one.ID, deleted) {
			comments[place].Replies = append(comments[place].Replies, one)
		}
	}
	told := comments[:0]
	for _, one := range comments {
		// A deleted thread's place stands for the replies told under it.
		if !gone[one.ID] || len(one.Replies) > 0 {
			told = append(told, one)
		}
	}
	return told, rows.Err()
}

// personNamed names someone by their address, or by their name without one, by
// the number a column has, in SQL.
func personNamed(column string) string {
	return `COALESCE((SELECT COALESCE(NULLIF(m.email_address, ''), m.display_name) FROM members m WHERE m.user_id = ` + column + `), '')`
}
