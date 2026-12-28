package v3

import (
	"context"
	"database/sql"
	"time"
)

// What a data protection rule finds changes no file, and a rule turned on
// finds it in as many as the server has: a change noted of each would have
// every screen and every synced folder read them all again. A window that has
// one of those files open goes by the change log, though — while it isn't told,
// what the rule keeps in the file is copied and printed out of it, and what a
// rule taken away kept stays kept —, so the change is noted of the files
// someone may have open, and of no other. Their versions stay as they are.

// openFor is how long after it was last opened a file may still be open: a
// day, as a window left open overnight is gone on with. One open for longer
// asks what became of its file as it is shown again.
const openFor = 24 * time.Hour

// openedLately is that whoever a state (s) is of opened its file since ?2, and
// didn't only put it in the drive: they have it as one they viewed then
// (insertFile), and thousands put in at once are open nowhere.
const openedLately = `s.viewed_by_me_time > ?2 AND s.viewed_by_me_time > COALESCE((SELECT MIN(r.received_time) FROM revisions r WHERE r.file_id = s.file_id),
	(SELECT f.created_time FROM files f WHERE f.id = s.file_id))`

// maybeOpen are the files that may be open at ?1: opened by someone since ?2,
// or by an editor whose token still opens them.
const maybeOpen = `SELECT s.file_id FROM members m CROSS JOIN file_user_state s INDEXED BY file_user_state_viewed ON s.user_id = m.user_id AND ` + openedLately + `
	UNION SELECT t.file_id FROM editor_tokens t WHERE t.expires_time > ?1`

// openNow are ?1 and ?2 of maybeOpen.
func openNow() (now, since string) {
	at := time.Now().UTC()
	return at.Format(timeLayout), at.Add(-openFor).Format(timeLayout)
}

// noteWhereOpen notes a change of those of some files that may be open.
func noteWhereOpen(ctx context.Context, tx *sql.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	now, since := openNow()
	_, err := tx.ExecContext(ctx, `INSERT INTO changes (change_type, file_id, removed, time) SELECT DISTINCT 'file', one.value, 0, ?1 FROM json_each(?3) one
		WHERE EXISTS (SELECT 1 FROM file_user_state s WHERE s.file_id = one.value AND `+openedLately+`)
			OR EXISTS (SELECT 1 FROM editor_tokens t WHERE t.file_id = one.value AND t.expires_time > ?1)`, now, since, listed(ids))
	return err
}

// noteRuleWhereOpen does as noteWhereOpen of the files a rule holds, however
// many those are: it goes through the ones that may be open.
func noteRuleWhereOpen(ctx context.Context, tx *sql.Tx, ruleID string) error {
	now, since := openNow()
	_, err := tx.ExecContext(ctx, `INSERT INTO changes (change_type, file_id, removed, time) SELECT 'file', open.file_id, 0, ?1 FROM (`+maybeOpen+`) open
		CROSS JOIN protection_findings g ON g.file_id = open.file_id AND g.rule_id = ?3 WHERE g.holds = 1`, now, since, ruleID)
	return err
}

// lookFirstWhereOpen has the files that may be open looked at before all the
// others (protectSome), whose turn may come minutes later.
func lookFirstWhereOpen(ctx context.Context, tx *sql.Tx) error {
	now, since := openNow()
	_, err := tx.ExecContext(ctx, `INSERT INTO protection_pending (file_id) SELECT open.file_id FROM (`+maybeOpen+`) open WHERE TRUE
		ON CONFLICT (file_id) DO UPDATE SET times = times + 1`, now, since)
	return err
}
