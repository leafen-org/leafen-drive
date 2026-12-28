package v3

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"leafen.org/leafen/internal/filetext"
)

// The words kept of the text files and the ZIPs that were there before the
// server told UTF-16 without its mark, Shift_JIS and GBK, and of the ZIPs from
// before it read a PDF whose fonts number their letters by a character
// collection (texts_doubted, which an update lists). They are looked at a few
// at a time once no file waits to be read, and a file whose words may read
// otherwise now is read again as one that just came is (search_texts.go): found
// by the words it had until those it says are here in their place.

// doubtTurn is how many files' kept words are looked at between two writes, and
// doubtSpan how long that goes on before what came meanwhile has its turn.
const (
	doubtTurn = 20
	doubtSpan = 5 * time.Second
)

// textInside is a text file's or a PDF's name among a ZIP's, which are kept a
// line each: one in a ZIP that wasn't told left no words, so its name is all
// that says there is one.
var textInside = regexp.MustCompile(`(?im)\.(pdf|txt|text|csv|tsv|tab|md|log|srt|smi|sub|ass|ssa|lrc|cue|nfo|ini|conf|cfg|properties|bat|cmd|reg|htm|html|xml|json|yml|yaml|sql|tex|bib|rst|c|h|cpp|java|js|css|py|rb|php|vbs)$`)

// doubtTexts looks at the words kept of files listed so, and has those that may
// read otherwise now read again, saying whether there is more to do.
func (api *API) doubtTexts(ctx context.Context) (bool, error) {
	db, until := api.store.DB(), time.Now().Add(doubtSpan)
	turns := newPace(ctx, db, &api.requests, doubtTurn, doubtTurn)
	for {
		ids, err := idsOf(ctx, db, `SELECT file_id FROM texts_doubted ORDER BY seq LIMIT ?`, doubtTurn)
		if err != nil || len(ids) == 0 {
			return false, err
		}
		var again []string
		for _, id := range ids {
			var mimeType, text string
			err := db.QueryRowContext(ctx, `SELECT f.mime_type, t.text FROM files f JOIN file_texts t ON t.file_id = f.id AND t.revision_id = f.head_revision_id
				WHERE f.id = ?`, id).Scan(&mimeType, &text)
			// Its words were never read, or a newer version's are to be.
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return false, err
			}
			if plainText(mimeType) && filetext.MisreadBefore(text) || !plainText(mimeType) && textInside.MatchString(text) {
				again = append(again, id)
			}
		}
		if err := inTransaction(ctx, db, func(tx querier) error {
			// After the files that came since, which wait from the start.
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO text_pending (file_id, retry_after) SELECT value, ? FROM json_each(?)`, Now(), listed(again)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM texts_doubted WHERE file_id IN (SELECT value FROM json_each(?))`, listed(ids))
			return err
		}); err != nil {
			return false, err
		}
		if len(again) > 0 || time.Now().After(until) {
			return true, nil
		}
		if err := turns.next(ctx); err != nil {
			return true, err
		}
	}
}
