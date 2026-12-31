package v3

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
	"leafen.org/leafen/internal/storedfiles"
)

// A part is brought in in turns. Each keeps the bytes of a few files in the
// drive's stored files, where nothing points to them and nobody sees them, and
// the last makes all of the items at once, in one write: until then nothing of
// the part is in the drive, and then all of it. A server that stops between
// two turns loses the turn it was in; one that was away for a day finds what
// it kept let go of (forgetContents) and keeps it again.

const (
	// bringTurnMost and bringTurnTime are how much one turn keeps and how long it goes on.
	bringTurnMost = 64 << 20
	bringTurnTime = 3 * time.Second
)

// bringState is how far a part is.
type bringState struct {
	// Looked says the part was looked through for what could run, and Left has
	// what of that stays out: a state that doesn't say so is of no turn before.
	Looked bool `json:"looked"`
	// Next is the item after those whose bytes are kept, by its number less one.
	Next int                 `json:"next"`
	Kept []bringKept         `json:"kept,omitempty"`
	Left []bringin.RiskyFile `json:"left,omitempty"`
}

// bringKept is a file's bytes kept: their record (contents), and the type its
// name and its bytes say it is, whatever the part would have said.
type bringKept struct {
	N    int    `json:"n"`
	Ref  string `json:"ref"`
	Type string `json:"type"`
}

// broughtRef is what a part made, by which it is found again: how many items
// it had, each of which has its own ID here (broughtID), and the first.
type broughtRef struct {
	ID    string `json:"id,omitempty"`
	Items int    `json:"items"`
}

// riskyFile tells of a file of a part that could run on someone's computer, by
// its number in it and the name it would have (readBringPart).
func riskyFile(number int, item bringItem, why bringin.RiskyKind) bringin.RiskyFile {
	return bringin.RiskyFile{ID: strconv.Itoa(number), Name: bringin.ShownName(item.Name), Bytes: item.Bytes, Why: why}
}

// riskyNumber is the number riskyFile told of one by.
func riskyNumber(one bringin.RiskyFile) int {
	number, _ := strconv.Atoi(one.ID)
	return number
}

// BringLook reads a part through and says what it truly holds.
func (api *API) BringLook(_ context.Context, looking bringin.Looking) (bringin.Contents, error) {
	opened, err := looking.Open()
	if err != nil {
		return bringin.Contents{}, err
	}
	defer opened.Close()
	part, err := readBringPart(opened)
	if err != nil {
		return bringin.Contents{}, err
	}
	risky, err := part.risky()
	return bringin.Contents{Counts: part.counts(), Risky: risky}, err
}

// risky are the files of a part that could run on someone's computer.
func (part *bringPart) risky() ([]bringin.RiskyFile, error) {
	var risky []bringin.RiskyFile
	for index, item := range part.items {
		if item.Folder {
			continue
		}
		why, err := bringin.Risky(item.Name, part.bytes(index+1), item.Bytes)
		if err != nil {
			return nil, err
		}
		if why != "" {
			risky = append(risky, riskyFile(index+1, item, why))
		}
	}
	return risky, nil
}

// BringPart brings a part in, a turn at a time.
func (api *API) BringPart(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
	person, err := api.bringerAlone(ctx, account.Identity{UserID: bringing.By})
	if err != nil {
		return bringin.Turn{}, err
	}
	opened, err := bringing.Open()
	if err != nil {
		return bringin.Turn{}, err
	}
	defer opened.Close()
	part, err := readBringPart(opened)
	if err != nil {
		return bringin.Turn{}, err
	}
	run := &bringRun{api: api, person: person, bringing: bringing, part: part, total: len(part.items)}
	if len(bringing.State) > 0 {
		if err := json.Unmarshal(bringing.State, &run.state); err != nil {
			return bringin.Turn{}, err
		}
	}
	if !run.state.Looked {
		if err := run.begin(); err != nil {
			return bringin.Turn{}, err
		}
	}
	if done, err := run.ended(ctx); err != nil || done != nil {
		return bringin.Turn{End: done}, err
	}
	if run.state.Next == 0 {
		// Before anything of it is kept.
		if err := run.fits(ctx, api.store.DB()); err != nil {
			return bringin.Turn{}, whyNotBrought(err)
		}
	}
	if run.state.Next < run.total {
		if err := run.keep(ctx); err != nil {
			return bringin.Turn{}, whyNotBrought(err)
		}
		return run.turn()
	}
	if again, err := run.make(ctx); err != nil {
		return bringin.Turn{}, whyNotBrought(err)
	} else if again {
		run.state = bringState{Looked: true, Left: run.state.Left}
		return run.turn()
	}
	return bringin.Turn{End: run.brought(ctx)}, nil
}

// bringRun is a part while a turn of it is under way.
type bringRun struct {
	api      *API
	person   member
	bringing bringin.Bringing
	part     *bringPart
	state    bringState
	total    int
}

// begin finds which files stay out: those that could run on a computer, but for
// what the person was shown and chose.
func (run *bringRun) begin() error {
	risky, err := run.part.risky()
	if err != nil {
		return err
	}
	run.state = bringState{Looked: true, Left: slices.DeleteFunc(risky, func(one bringin.RiskyFile) bool { return slices.Contains(run.bringing.Take, one.ID) })}
	return nil
}

// stays says why a file stays out, by its number.
func (run *bringRun) stays(number int) (bringin.RiskyKind, bool) {
	at := slices.IndexFunc(run.state.Left, func(one bringin.RiskyFile) bool { return riskyNumber(one) == number })
	if at < 0 {
		return "", false
	}
	return run.state.Left[at].Why, true
}

func (run *bringRun) turn() (bringin.Turn, error) {
	state, err := json.Marshal(run.state)
	return bringin.Turn{State: state, Done: run.state.Next, Total: run.total + 1}, err
}

func (run *bringRun) id(number int) string {
	return broughtID(run.bringing.ID, run.bringing.Part.N, number)
}

// place is the folder it all goes in.
func (run *bringRun) place(ctx context.Context, q querier) (*file, error) {
	folder, err := run.api.parentFor(ctx, q, run.person, []string{run.placeID()})
	if err == nil && folder.Trashed {
		err = errBringNoPlace
	}
	return folder, err
}

func (run *bringRun) placeID() string {
	if run.bringing.Place == "" {
		return "root"
	}
	return run.bringing.Place
}

// fits refuses what couldn't be made at the end: in a folder the person may
// add nothing to or as deep as folders go, past a storage limit, or for
// someone who makes no files.
func (run *bringRun) fits(ctx context.Context, q querier) error {
	folder, err := run.place(ctx, q)
	if err != nil {
		return err
	}
	bytes, files, height, depths := int64(0), 0, -1, make([]int, len(run.part.items)+1)
	for index, item := range run.part.items {
		number := index + 1
		if item.Folder {
			if item.In > 0 {
				depths[number] = depths[item.In] + 1
			}
			height = max(height, depths[number])
		} else if _, stays := run.stays(number); !stays {
			files, bytes = files+1, bytes+item.Bytes
		}
	}
	if height >= 0 {
		if err := fitsBelow(ctx, q, folder, height); err != nil {
			return err
		}
	}
	if files > 0 {
		if err := run.api.mayMakeFiles(ctx, run.person.UserID); err != nil {
			return err
		}
	}
	owner := run.person.UserID
	if folder.Drive.Valid {
		owner = ""
	}
	if short, err := run.api.shortBy(ctx, q, folder.Drive.String, owner, bytes); err != nil {
		return err
	} else if short > 0 {
		return errBringNoRoom
	}
	return nil
}

// keep keeps the bytes of the next files, as many as a turn takes.
func (run *bringRun) keep(ctx context.Context) (err error) {
	until, kept := time.Now().Add(bringTurnTime), int64(0)
	bodies, numbers := []*content{}, []int{}
	defer func() {
		if err != nil {
			for _, body := range bodies {
				run.api.dropPieces(ctx, body.pieces)
			}
		}
	}()
	next := run.state.Next
	for ; next < run.total && kept < bringTurnMost && time.Now().Before(until); next++ {
		number, item := next+1, run.part.items[next]
		if _, stays := run.stays(number); item.Folder || stays {
			continue
		}
		body, err := run.put(ctx, number, item)
		if err != nil {
			return err
		}
		bodies, numbers, kept = append(bodies, body), append(numbers, number), kept+item.Bytes
	}
	tx, err := run.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	more := make([]bringKept, 0, len(bodies))
	for at, body := range bodies {
		ref, err := recordContent(ctx, tx, body)
		if err != nil {
			return err
		}
		more = append(more, bringKept{N: numbers[at], Ref: ref, Type: body.mimeType})
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	run.state.Kept, run.state.Next = append(run.state.Kept, more...), next
	return nil
}

// put puts a file's bytes in the stored files, whole and as the part says they are.
func (run *bringRun) put(ctx context.Context, number int, item bringItem) (*content, error) {
	from := bufio.NewReader(run.part.bytes(number))
	head, _ := from.Peek(512)
	kind := typeFor(item.Name, head)
	body, err := run.api.putPieces(ctx, from, item.Bytes)
	switch {
	case errors.Is(err, storedfiles.ErrNoRoom):
		return nil, errBringNoRoom
	case err != nil:
		return nil, err
	}
	if body.sha256 != item.SHA256 {
		run.api.dropPieces(ctx, body.pieces)
		return nil, errBringBroken
	}
	body.mimeType = kind
	return body, nil
}

// make makes all of the items in one write. Again says the bytes kept for
// some were let go of meanwhile, so they are to be kept again.
func (run *bringRun) make(ctx context.Context) (again bool, err error) {
	tx, err := run.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	q := &prepared{Tx: tx, made: map[string]*sql.Stmt{}}
	// As it is now: the days may have gone by since it was asked.
	if err := run.fits(ctx, q); err != nil {
		return false, err
	}
	folder, err := run.place(ctx, q)
	if err != nil {
		return false, err
	}
	kept := map[int]bringKept{}
	for _, one := range run.state.Kept {
		kept[one.N] = one
	}
	for index, item := range run.part.items {
		number := index + 1
		if _, stays := run.stays(number); stays {
			continue
		}
		var body *content
		if !item.Folder {
			if body, err = keptContent(ctx, q, kept[number], item.Name); errors.Is(err, sql.ErrNoRows) {
				return true, nil
			} else if err != nil {
				return false, err
			}
		}
		if err := run.insert(ctx, q, number, item, folder.ID, body); err != nil {
			return false, err
		}
	}
	return false, tx.Commit()
}

// keptContent is a content kept before, as a new item takes it;
// sql.ErrNoRows for one let go of.
func keptContent(ctx context.Context, q querier, one bringKept, name string) (*content, error) {
	body := &content{key: one.Ref, mimeType: one.Type, originalName: name}
	var sha1 sql.NullString
	err := q.QueryRowContext(ctx, `SELECT size, md5, sha256, sha1 FROM contents WHERE 'c:' || id = ?`, one.Ref).Scan(&body.size, &body.md5, &body.sha256, &sha1)
	body.sha1 = sha1.String
	return body, err
}

func (run *bringRun) insert(ctx context.Context, q querier, number int, item bringItem, place string, body *content) error {
	id, parent := run.id(number), place
	if item.In > 0 {
		parent = run.id(item.In)
	}
	// Theirs alone, whatever access the organization gives what people make themselves.
	wanted := metadata{fileChangeWire: fileChangeWire{ID: &id, Name: &item.Name, Parents: []string{parent}}, unseen: true, quiet: true}
	if item.Folder {
		folder := FolderType
		wanted.MimeType = &folder
	}
	if _, err := run.api.insertFile(ctx, q, run.person, wanted, body); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `UPDATE files SET origin_source = ? WHERE id = ?`, broughtFrom(run.bringing.ID), id); err != nil {
		return err
	}
	if body == nil {
		return nil
	}
	return run.api.roomFor(ctx, q, run.person, id, body.size)
}

// ended is what the part became where all of it was made before, nil where it wasn't.
func (run *bringRun) ended(ctx context.Context) (*bringin.Brought, error) {
	for index := range run.part.items {
		if _, stays := run.stays(index + 1); stays {
			continue
		}
		made, err := usedID(ctx, run.api.store.DB(), run.id(index+1))
		if err != nil || !made {
			return nil, err
		}
		return run.brought(ctx), nil
	}
	// Nothing of it was chosen.
	return run.brought(ctx), nil
}

// brought is what the part became: the item shared, or, where that itself
// stays out, the folder it was to go in.
func (run *bringRun) brought(ctx context.Context) *bringin.Brought {
	ref, opens := broughtRef{Items: run.total}, drivePage(&file{ID: run.placeID(), MimeType: FolderType})
	if _, stays := run.stays(1); !stays {
		top := &file{ID: run.id(1), MimeType: FolderType}
		if !run.part.items[0].Folder && len(run.state.Kept) > 0 {
			top.MimeType = run.state.Kept[0].Type
		}
		ref.ID, opens = top.ID, run.api.pageOf(ctx, top)
	}
	written, _ := json.Marshal(ref)
	brought := &bringin.Brought{N: run.bringing.Part.N, Kind: bringin.KindFiles, Opens: opens, Ref: written}
	for index, item := range run.part.items {
		if why, stays := run.stays(index + 1); stays {
			brought.LeftOut = append(brought.LeftOut, bringin.LeftOut{What: "file", Name: item.Name, Why: whyRisky(why)})
		}
	}
	return brought
}

func whyRisky(kind bringin.RiskyKind) meant.Line {
	switch kind {
	case bringin.RiskyMacro:
		return meant.DriveBringMacroLeft
	case bringin.RiskyPacked:
		return meant.DriveBringPackedLeft
	}
	return meant.DriveBringProgramLeft
}
