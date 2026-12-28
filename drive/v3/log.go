package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/leafen-drive/drive/guarded"
)

// The drive's log (store: log_events), which the administrators read
// (log_read.go). A change is written to it beside the change, in its
// transaction (record). What only reads — a file opened, its content taken —
// comes far more often than changes: it is gathered and written a few seconds'
// worth at a time (saw), so no one's reading waits for the drive's one
// connection; a server that stops loses those seconds.
//
// What a person's own screens and what a program of theirs read are two events:
// a person views a file, or downloads it; a key or an app accesses its content;
// a synced folder (WebDAV) syncs it. Small pictures and what the screens read
// ahead are none.

// The log's events that aren't changes, by the Reports API's names, and the one
// change that comes over and over.
const (
	eventView     = "view"
	eventDownload = "download"
	eventAccess   = "access_item_content"
	eventSync     = "sync_item_content"
	eventSearch   = "search"
	eventTakeout  = "takeout"
	eventEdit     = "edit"
)

// callerDevice is who did what an app password did: a synced folder.
const callerDevice = "DEVICE"

const (
	// logEvery is how long what was seen waits to be written.
	logEvery = 2 * time.Second
	// seenAgain is how long after a person read a file their reading it on is
	// still the same event: a film sought through, a document's pages, a
	// screen drawn again. It runs from the last read, not the first.
	seenAgain = 10 * time.Minute
	// takenAgain is the same of a download, whose parts come within a minute.
	takenAgain = time.Minute
	// logTurn is how many events one write takes, so that the log of a large
	// folder downloaded keeps no one waiting.
	logTurn = 100
	// waitingMost is how many events wait to be written before a write of
	// them all starts at once, and how many wait while the drive can't be
	// written.
	waitingMost = 20000
	// waitingCeiling is how many may wait while that write is under way, so
	// a server whose log falls behind keeps its memory; those past it are
	// counted, and said in the server's log.
	waitingCeiling = 10 * waitingMost
)

// happening is an event of the log.
type happening struct {
	// log is the log it is of, "" for what people did with files.
	log                  string
	time, event          string
	actorID, actor       string
	caller, app          string
	file, title, mime    string
	drive, owner, detail string
	// was is who could open the item before its sharing changed.
	was string
	// address is where it was done from, "" while none is kept
	// (log_addresses.go).
	address string

	// alerts is the rule the event raises an alert of, about the item.
	alerts *protectionRule
	item   *file
}

// watching gathers what was seen until it is written.
type watching struct {
	sync.Mutex
	// writing is held while what was taken from waiting is written, so the
	// server's stop (WriteLog) waits for a write under way before the rest.
	writing sync.Mutex
	waiting []happening
	lately  map[string]time.Time // until when each event met again is the same one
	soon    bool
	// flushing is whether a write of them all, started as waitingMost
	// waited, is under way.
	flushing bool
	// failing is whether the last write failed; missed counts the events
	// that came past waitingMost meanwhile, or past waitingCeiling, said in
	// the server's log.
	failing bool
	missed  int
}

// through is what a person's request came through: themselves, a key, an app
// password or an app, the last with its name.
func through(who account.Identity) (caller, app string) {
	switch {
	case who.App.ID != "":
		return who.App.ID, who.App.Name
	case who.Key():
		return directory.CallerKey, ""
	case who.PasswordID != "":
		return callerDevice, ""
	}
	return directory.CallerUser, ""
}

// happened is an event a person did with an item, "" for the owner where the
// row says it (writeLog).
func happened(person member, item *file, event string, detail map[string]any) happening {
	caller, app := through(person.Identity)
	one := happening{time: Now(), event: event, actorID: person.UserID, actor: person.Email, caller: caller, app: app, detail: "{}", address: person.address()}
	if item != nil {
		one.file, one.title, one.mime, one.drive, one.owner = item.ID, item.Name, item.MimeType, item.Drive.String, item.OwnerEmail
		if slices.Contains(sharingEvents, event) {
			one.was = item.openedBy
		}
	}
	if len(detail) > 0 {
		if text, err := json.Marshal(detail); err == nil {
			one.detail = string(text)
		}
	}
	return one
}

// saw gathers an event that changed nothing, once for a run of the same one.
// It never waits for the drive's connection: it is called inside requests'
// transactions too (a file's viewedByMeTime), which hold that connection.
func (api *API) saw(person member, item *file, event string, detail map[string]any) {
	one := happened(person, item, event, detail)
	now, again := time.Now(), seenAgain
	switch {
	case person.anonymous():
		again = anonymousAgain
	case event == eventDownload:
		again = takenAgain
	case event == eventSearch, event == eventTakeout:
		again = 0
	}
	api.watched.Lock()
	if again > 0 {
		key := strings.Join([]string{one.event, one.actorID, one.caller, one.file, one.detail, addressPlace(one.address)}, "\x00")
		met := now.Before(api.watched.lately[key])
		if !met || !person.anonymous() {
			api.watched.lately[key] = now.Add(again)
		}
		if met {
			api.watched.Unlock()
			return
		}
	}
	full := api.wait(one)
	api.watched.Unlock()
	if full {
		go api.flushGuarded()
	}
}

// keep has an event written with the next of them (wait); as saw, it never
// waits for the drive's connection, being called inside transactions.
func (api *API) keep(one happening) {
	api.watched.Lock()
	full := api.wait(one)
	api.watched.Unlock()
	if full {
		go api.flushGuarded()
	}
}

// wait has an event written with the next of them; the caller holds watched.
// Once waitingMost wait, it answers that the caller is to start a write of
// them all (flush), once while one is under way, so that a burst — a large
// folder downloaded as a ZIP, every file of it an event — keeps every one.
// While the drive can't be written, those past waitingMost are counted, and
// while a write is behind, those past waitingCeiling; both are said in the
// server's log once it is written again.
func (api *API) wait(one happening) bool {
	if len(api.watched.waiting) >= waitingCeiling || len(api.watched.waiting) >= waitingMost && api.watched.failing {
		api.watched.missed++
		return false
	}
	api.watched.waiting = append(api.watched.waiting, one)
	if !api.watched.soon {
		api.watched.soon = true
		time.AfterFunc(logEvery, api.writeSeen)
	}
	if len(api.watched.waiting) >= waitingMost && !api.watched.failing && !api.watched.flushing {
		api.watched.flushing = true
		return true
	}
	return false
}

// flush writes what waits, again while as many as waitingMost came
// meanwhile; it runs on its own, so whoever brought the events goes on.
func (api *API) flush() {
	for {
		api.writeSeen()
		api.watched.Lock()
		again := len(api.watched.waiting) >= waitingMost && !api.watched.failing
		if !again {
			api.watched.flushing = false
		}
		api.watched.Unlock()
		if !again {
			return
		}
	}
}

// flushGuarded writes what waits, a panic in the write ending that write
// alone: what waits stays, and the next event that fills the wait starts
// another.
func (api *API) flushGuarded() {
	if guarded.Run("writing the drive's log", api.flush) {
		api.watched.Lock()
		api.watched.flushing = false
		api.watched.Unlock()
	}
}

// keepUp is for a caller that brings many events at once and holds no
// transaction (a ZIP's files): once as many wait as wait at most, it writes
// them, waiting for a write under way, before it brings more — so the
// events of a burst wait a turn at a time rather than all at once.
func (api *API) keepUp() {
	api.watched.Lock()
	behind := len(api.watched.waiting) >= waitingMost && !api.watched.failing
	api.watched.Unlock()
	if behind {
		api.writeSeen()
	}
}

// forPictureParam is the parameter by which a screen says it reads a file's
// content out of sight, to draw the small picture or the pages the file
// lacks, with no one looking at it.
const forPictureParam = "leafenForPicture"

// readsForPicture says whether a request reads a file's content for its
// picture. Only one who may edit the file gives it one: anyone else's reading
// is a view, whatever their request says.
func readsForPicture(request *http.Request, person member, role string) bool {
	caller, _ := through(person.Identity)
	return caller == directory.CallerUser && atLeast(role, "writer") && request.URL.Query().Get(forPictureParam) == "true"
}

// drawnFrom is saw for a file whose content a screen read for its picture: its
// person had it read and didn't view it, so it isn't among the file's views.
func (api *API) drawnFrom(person member, item *file) {
	api.saw(person, item, eventAccess, nil)
}

// read is saw for someone reading a file's content: what they did is told by
// what their request came through.
func (api *API) read(person member, item *file) {
	switch caller, _ := through(person.Identity); caller {
	case directory.CallerUser:
		api.saw(person, item, eventView, nil)
	case callerDevice:
		api.saw(person, item, eventSync, nil)
	default:
		api.saw(person, item, eventAccess, nil)
	}
}

// sawByAddress is read for content at an address someone was given (no
// request of theirs carries who they are), or downloaded from it, or read
// from it for the file's picture.
func (api *API) sawByAddress(ctx context.Context, userID, caller string, item *file, download, picture bool) {
	person := member{Identity: account.Identity{UserID: userID}, from: api.from(ctx)}
	switch {
	case caller == directory.CallerKey:
		person.ConnectionID = caller
	case caller == callerDevice:
		person.PasswordID = caller
	case caller != directory.CallerUser:
		person.App = account.App{ID: caller}
	}
	if download {
		api.saw(person, item, eventDownload, nil)
		return
	}
	if picture {
		api.drawnFrom(person, item)
		return
	}
	api.read(person, item)
}

// writeSeen writes what was seen since the last time, a turn at a time.
func (api *API) writeSeen() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	api.writeSeenWithin(ctx)
}

// WriteLog writes what waits to be written, for the server's stop, once no
// request of the drive is under way: a write under way ends first. It
// answers how many events still wait, not written as ctx ended.
func (api *API) WriteLog(ctx context.Context) int {
	api.writeSeenWithin(ctx)
	api.watched.Lock()
	defer api.watched.Unlock()
	return len(api.watched.waiting)
}

// writeSeenWithin is writeSeen until ctx ends; what isn't written waits for
// the next time.
func (api *API) writeSeenWithin(ctx context.Context) {
	defer func() { guarded.Note("writing the drive's log", recover()) }()
	api.watched.writing.Lock()
	defer api.watched.writing.Unlock()
	api.watched.Lock()
	waiting := api.watched.waiting
	api.watched.waiting, api.watched.soon = nil, false
	for key, until := range api.watched.lately {
		if !time.Now().Before(until) {
			delete(api.watched.lately, key)
		}
	}
	api.watched.Unlock()
	if len(waiting) == 0 {
		return
	}
	var err error
	for len(waiting) > 0 && err == nil {
		turn := waiting[:min(logTurn, len(waiting))]
		if err = api.writeTurn(ctx, turn); err == nil {
			waiting = waiting[len(turn):]
		}
	}
	api.watched.Lock()
	defer api.watched.Unlock()
	if err == nil {
		if api.watched.missed > 0 {
			log.Printf("drive: its log missed %d events while it couldn't be written or was behind", api.watched.missed)
		}
		api.watched.failing, api.watched.missed = false, 0
		return
	}
	log.Printf("drive: its log waits with %d events: %v", len(waiting), err)
	api.watched.failing = true
	api.watched.waiting = append(waiting, api.watched.waiting...)
	if !api.watched.soon && !api.ended() {
		api.watched.soon = true
		time.AfterFunc(time.Minute, api.writeSeen)
	}
}

func (api *API) writeTurn(ctx context.Context, events []happening) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	api.forgetAddresses(ctx, events)
	if err := writeLog(ctx, tx, events...); err != nil {
		return err
	}
	administrators := sync.OnceValues(func() ([]string, error) { return api.administrators(ctx, tx) })
	for _, one := range events {
		if err := api.viewed(ctx, tx, one); err != nil {
			return err
		}
		if one.alerts == nil {
			continue
		}
		if err := api.raise(ctx, tx, one.alerts, one.item, one.event, one.actorID, administrators); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if api.protection.raised.Swap(false) {
		api.indexSoon()
	}
	return nil
}

// visibilityNow is the SQL of who may open an item now, by the Reports API's
// words: the widest of what its own permissions and its folders' give, but to
// its owner, or once ended. What is in another's folder is open to them, who
// edits it (heldRole).
const visibilityNow = `(WITH RECURSIVE up(id, parent, shut, owner, depth) AS (
		SELECT id, parent_id, inherited_permissions_disabled, owner_id, 0 FROM files WHERE id = ?
		UNION ALL SELECT f.id, f.parent_id, f.inherited_permissions_disabled, f.owner_id, up.depth + 1 FROM up JOIN files f ON f.id = up.parent WHERE up.shut = 0 AND up.depth < 100)
	SELECT CASE MAX(wide)
		WHEN 6 THEN 'public_on_the_web' WHEN 5 THEN 'people_with_link' WHEN 4 THEN 'public_in_the_domain' WHEN 3 THEN 'people_within_domain_with_link'
		WHEN 2 THEN 'shared_internally' ELSE 'private' END
	FROM (SELECT CASE p.type WHEN 'anyone' THEN 5 + p.allow_file_discovery WHEN 'domain' THEN 3 + p.allow_file_discovery ELSE 2 END AS wide
			FROM (SELECT owner AS owner_id FROM up WHERE depth = 0) f, up JOIN permissions p ON p.file_id = up.id OR p.drive_id = up.id WHERE ` + toOther + `
		UNION ALL SELECT 2 FROM up WHERE owner <> (SELECT owner FROM up WHERE depth = 0)))`

// readOpenedBy keeps with an item who may open it now, before its sharing is
// changed: the log tells of the change by what was before it and after.
func readOpenedBy(ctx context.Context, q querier, item *file) error {
	return q.QueryRowContext(ctx, `SELECT `+visibilityNow, item.ID).Scan(&item.openedBy)
}

// writeLog writes events, filling in whose the item is and who may open it.
func writeLog(ctx context.Context, q querier, events ...happening) error {
	for _, one := range events {
		if one.event == eventEdit {
			// An editor saves again and again: ten minutes of it are one line.
			var lately bool
			if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM log_events WHERE file_id = ? AND time > ? AND event = ? AND actor_id = ? AND caller = ? AND ip_address = ?)`,
				one.file, time.Now().Add(-seenAgain).UTC().Format(timeLayout), one.event, one.actorID, one.caller, one.addressToKeep()).Scan(&lately); err != nil {
				return err
			}
			if lately {
				continue
			}
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO log_events (log, time, event, actor_id, actor, caller, app, file_id, title, mime_type, drive_id, owner, visibility, old_visibility, detail, ip_address)
			VALUES (COALESCE(NULLIF(?, ''), 'drive'), ?, ?, ?, COALESCE(NULLIF(?, ''), (SELECT COALESCE(NULLIF(email_address, ''), display_name) FROM members WHERE user_id = ?), ''), ?, ?, ?, ?, ?,
			COALESCE(NULLIF(?, ''), (SELECT drive_id FROM files WHERE id = ?), ''),
			COALESCE((SELECT name FROM drives WHERE id = NULLIF(?, '')), NULLIF(?, ''), (SELECT COALESCE(d.name, NULLIF(m.email_address, ''), m.display_name)
				FROM files f LEFT JOIN drives d ON d.id = f.drive_id LEFT JOIN members m ON m.user_id = f.owner_id WHERE f.id = ?), ''),
			CASE WHEN ? = '' THEN '' ELSE `+visibilityNow+` END, ?, ?, ?)`,
			one.log, one.time, one.event, one.actorID, one.actor, one.actorID, one.caller, one.app, one.file, one.title, one.mime, one.drive, one.file,
			one.drive, one.owner, one.file, one.file, one.file, one.was, one.detail, one.addressToKeep()); err != nil {
			return err
		}
	}
	return nil
}

// forgetLog lets go of what the log has kept its six months.
func (api *API) forgetLog(ctx context.Context, now time.Time) error {
	before := now.AddDate(0, -6, 0).UTC().Format(timeLayout)
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, api.store.DB(), `SELECT id FROM log_events WHERE time < ? ORDER BY time LIMIT ?`, before, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM log_events WHERE id IN (SELECT CAST(value AS INTEGER) FROM json_each(?))`)
	})
}
