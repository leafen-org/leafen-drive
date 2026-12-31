package v3

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// takenItem is an item that goes, by its number in the part (bringItem).
type takenItem struct {
	bringItem
	id, mimeType, head, blob string
}

// takenTree is what goes of a file or a folder, and what of it stays.
type takenTree struct {
	name  string
	items []takenItem
	// closed are the files that stay as a link to the folder wouldn't give
	// them: whose access is limited, or whose owner or the organization keeps
	// their content; shortcuts lead to what stays here.
	closed, shortcuts int
}

func (tree *takenTree) files() (files, folders int, documents bool) {
	for _, item := range tree.items {
		if item.Folder {
			folders++
			continue
		}
		files++
		documents = documents || officeKinds[item.mimeType]
	}
	return files, folders, documents
}

// takenNow is takes as the drive stands at one moment, with, where counts are
// asked for, what is known here of the items that stays. It asks the same of each of what may be thousands,
// so it makes each of its questions once.
func (api *API) takenNow(ctx context.Context, person member, thing bringin.Thing, counts bool) (*takenTree, []bringin.Count, error) {
	tx, err := api.store.DB().Reads().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	q := &prepared{Tx: tx, made: map[string]*sql.Stmt{}}
	tree, err := api.takes(ctx, q, person, thing)
	if err != nil || !counts {
		return tree, nil, err
	}
	stays, err := tree.stays(ctx, q)
	return tree, stays, err
}

// takes finds what goes of an item, as opening it to anyone with the link
// would let someone take it: that is what this is (publishingAllows), and so
// who may do the one may do the other. What such a link wouldn't open in a
// folder stays, though its sharer sees it.
func (api *API) takes(ctx context.Context, q querier, person member, thing bringin.Thing) (*takenTree, error) {
	top, role, err := api.find(ctx, q, person, thing.ID, "reader")
	switch {
	case errors.Is(err, errNotFound), errors.Is(err, errAppManages):
		return nil, errTakeGone
	case err != nil:
		return nil, err
	case top.Trashed:
		return nil, errTakeGone
	case top.isShortcut(), top.isDriveTop(), !top.Parent.Valid, !mayShare(top, role):
		return nil, errTakeNotYours
	case !top.isFolder() && keptByOwner(top, role):
		return nil, errTakeKept
	}
	if err := api.linkAllows(ctx, q, person, top); err != nil {
		return nil, err
	}
	tree := &takenTree{name: top.Name}
	if err := tree.add(top, 0); err != nil {
		return nil, err
	}
	if !top.isFolder() {
		return tree, tree.contents(ctx, q)
	}
	roles := api.rolesOf(q, person)
	// A level at a time, each folder before what is in it.
	for at := 0; at < len(tree.items); at++ {
		if !tree.items[at].Folder {
			continue
		}
		inside, err := itemsInside(ctx, q, tree.items[at].id)
		if err != nil {
			return nil, err
		}
		for _, item := range inside {
			goes, err := api.goesAlong(ctx, q, person, roles, item)
			if err != nil {
				return nil, err
			}
			switch {
			case item.isShortcut():
				tree.shortcuts++
			case !goes:
				tree.closed++
			default:
				if err := tree.add(item, at+1); err != nil {
					return nil, err
				}
			}
		}
	}
	if files, folders, _ := tree.files(); files == 0 && folders == 1 {
		return nil, errTakeNothing
	}
	return tree, tree.contents(ctx, q)
}

// linkAllows says whether an item may be opened to anyone with the link.
func (api *API) linkAllows(ctx context.Context, q querier, person member, item *file) error {
	err := api.publisherAllows(ctx, q, person, item, true)
	refused := new(apiError)
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refused) && refused.reason == "sensitiveContentBlocked":
		return errTakeProtected
	case errors.As(err, &refused):
		return errTakeKept
	}
	return err
}

// goesAlong says whether an item in a folder that goes does.
func (api *API) goesAlong(ctx context.Context, q querier, person member, roles *roles, item *file) (bool, error) {
	if item.isShortcut() || item.InheritedOff {
		return false, nil
	}
	role, err := roles.of(ctx, item)
	if err != nil || role == "" || !item.isFolder() && keptByOwner(item, role) {
		return false, err
	}
	err = api.linkAllows(ctx, q, person, item)
	if errors.As(err, new(*bringin.Refusal)) {
		return false, nil
	}
	return err == nil, err
}

func (tree *takenTree) add(item *file, in int) error {
	if len(tree.items) == bringItemsMost {
		return errTakeTooMany
	}
	tree.items = append(tree.items, takenItem{bringItem: bringItem{In: in, Name: item.Name, Folder: item.isFolder()}, id: item.ID, mimeType: item.MimeType, head: item.HeadRevision.String})
	return nil
}

// contents finds what each file that goes has in it now.
func (tree *takenTree) contents(ctx context.Context, q querier) error {
	heads, at := []string{}, map[string]int{}
	for index, item := range tree.items {
		if !item.Folder && item.head != "" {
			heads, at[item.head] = append(heads, item.head), index
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT r.id, r.blob, r.size FROM json_each(?) j CROSS JOIN revisions r ON r.id = j.value`, listed(heads))
	if err != nil {
		return err
	}
	defer rows.Close()
	found := 0
	for ; rows.Next(); found++ {
		var id, blob string
		var size int64
		if err := rows.Scan(&id, &blob, &size); err != nil {
			return err
		}
		tree.items[at[id]].blob, tree.items[at[id]].Bytes = blob, size
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(heads) {
		return errors.New("v3: a file's current version isn't there")
	}
	return nil
}

// itemsInside are the items in a folder that aren't in the trash, by name: at
// most one more than a part holds, and of each what says who may take it.
func itemsInside(ctx context.Context, q querier, folder string) ([]*file, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+fileColumns+` FROM files f INDEXED BY files_parent WHERE f.parent_id = ? AND f.trashed = 0 ORDER BY f.name, f.id LIMIT ?`,
		folder, bringItemsMost+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*file{}
	for rows.Next() {
		item := new(file)
		if err := rows.Scan(item.columns()...); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// takesOnly refuses what no file goes as: without its content, or as anyone on
// the web sees it — an office file published on the web is another copy, with
// no formulas and nothing hidden in it, and what goes is the file.
func takesOnly(shapeOnly, public bool) error {
	switch {
	case shapeOnly:
		return errTakeNoShape
	case public:
		return errTakeNotYours
	}
	return nil
}

// BringOffer says what of a file or a folder would go.
func (api *API) BringOffer(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool) (bringin.Offer, error) {
	person, err := api.bringer(ctx, by)
	if err != nil {
		return bringin.Offer{}, err
	}
	if err := takesOnly(shapeOnly, public); err != nil {
		return bringin.Offer{}, err
	}
	tree, stays, err := api.takenNow(ctx, person, thing, true)
	if err != nil {
		return bringin.Offer{}, err
	}
	files, folders, documents := tree.files()
	risky, err := api.riskyIn(ctx, tree)
	if err != nil {
		return bringin.Offer{}, err
	}
	tells, err := api.tellsOf(ctx, tree)
	return bringin.Offer{Title: tree.name, Goes: bringin.Contents{Counts: append(bringCounts(files, folders), tells...), Risky: risky},
		Stays: stays, Needs: bringNeeds(documents)}, err
}

// stays is what is known here of the items that go and doesn't go with them.
func (tree *takenTree) stays(ctx context.Context, q querier) ([]bringin.Count, error) {
	ids := make([]string, 0, len(tree.items))
	for _, item := range tree.items {
		ids = append(ids, item.id)
	}
	counts := []bringin.Count{}
	for _, each := range []struct{ of, query string }{
		{"comments", `SELECT COUNT(*) FROM comments WHERE deleted = 0 AND file_id IN (SELECT value FROM json_each(?))`},
		{"versions", `SELECT COUNT(*) FROM revisions r JOIN files f ON f.id = r.file_id WHERE r.id IS NOT f.head_revision_id AND f.id IN (SELECT value FROM json_each(?))`},
		{"people", `SELECT COUNT(DISTINCT COALESCE(user_id, group_id, domain, id)) FROM permissions WHERE type <> 'anyone' AND role <> 'owner' AND file_id IN (SELECT value FROM json_each(?))`},
	} {
		var n int
		if err := q.QueryRowContext(ctx, each.query, listed(ids)).Scan(&n); err != nil {
			return nil, err
		}
		counts = append(counts, bringin.Count{Of: each.of, N: n})
	}
	counts = append(counts, bringin.Count{Of: "shortcuts", N: tree.shortcuts}, bringin.Count{Of: "closed", N: tree.closed})
	return slices.DeleteFunc(counts, func(count bringin.Count) bool { return count.N == 0 }), nil
}

// riskyIn are the files that go which could run on someone's computer.
func (api *API) riskyIn(ctx context.Context, tree *takenTree) ([]bringin.RiskyFile, error) {
	var risky []bringin.RiskyFile
	for index, item := range tree.items {
		if item.Folder || item.blob == "" {
			continue
		}
		content, err := api.openContent(ctx, item.blob)
		if err != nil {
			return nil, err
		}
		why, err := bringin.Risky(item.Name, &archiveReader{from: content}, item.Bytes)
		content.Close()
		if err != nil {
			return nil, err
		}
		if why != "" {
			risky = append(risky, riskyFile(index+1, item.bringItem, why))
		}
	}
	return risky, nil
}

// BringPack writes a part of a file or a folder.
func (api *API) BringPack(ctx context.Context, packing bringin.Packing) (bringin.Packed, error) {
	person, err := api.bringerAlone(ctx, packing.By)
	if err != nil {
		return bringin.Packed{}, err
	}
	if err := takesOnly(packing.ShapeOnly, packing.Public); err != nil {
		return bringin.Packed{}, err
	}
	tree, _, err := api.takenNow(ctx, person, packing.Thing, false)
	if err != nil {
		return bringin.Packed{}, err
	}
	files, folders, documents := tree.files()
	packed := bringin.Packed{Version: bringVersion, Title: tree.name, Holds: bringin.Contents{Counts: bringCounts(files, folders)}, Needs: bringNeeds(documents)}
	if packed.Holds.Risky, err = api.riskyIn(ctx, tree); err != nil {
		return bringin.Packed{}, err
	}
	author, err := api.authorWord(ctx, person.UserID)
	if err != nil {
		return bringin.Packed{}, err
	}
	out := &partWriter{Writer: packing.Out}
	archive := zip.NewWriter(out)
	list := bringList{Format: bringFormat, Items: make([]bringItem, 0, len(tree.items))}
	for index, item := range tree.items {
		if !item.Folder {
			into, err := archive.CreateHeader(&zip.FileHeader{Name: bringEntry(index + 1), Method: zip.Store})
			if err != nil {
				return bringin.Packed{}, err
			}
			// What is in a file its sharer means to give; what the drive says of it is held to what may not leave.
			err = out.insideOf(archive, bringin.Unwatched(packing.Out), func() (err error) {
				item.Bytes, item.SHA256, err = api.packBytes(ctx, item, author, into)
				return err
			})
			if err != nil {
				return bringin.Packed{}, err
			}
			for at := range packed.Holds.Risky {
				if one := &packed.Holds.Risky[at]; riskyNumber(*one) == index+1 {
					one.Bytes = item.Bytes
				}
			}
			// As a download is: the bytes leave the drive in the sharer's name.
			api.saw(person, &file{ID: item.id, Name: item.Name, MimeType: item.mimeType}, eventDownload, nil)
			api.keepUp()
		}
		list.Items = append(list.Items, item.bringItem)
	}
	written, err := json.Marshal(list)
	if err != nil {
		return bringin.Packed{}, err
	}
	into, err := archive.CreateHeader(&zip.FileHeader{Name: bringListName, Method: zip.Store})
	if err == nil {
		_, err = into.Write(written)
	}
	return packed, cmp.Or(err, archive.Close())
}

// partWriter is where a part goes: to one place what the drive writes, and to
// another what is in its files.
type partWriter struct{ io.Writer }

// insideOf has what a file's writing puts in the archive go to another place,
// and nothing written before or after it.
func (out *partWriter) insideOf(archive *zip.Writer, inside io.Writer, write func() error) error {
	if err := archive.Flush(); err != nil {
		return err
	}
	outside := out.Writer
	out.Writer = inside
	defer func() { out.Writer = outside }()
	return cmp.Or(write(), archive.Flush())
}

// packBytes writes a file's bytes as they go, without what they say of who
// made it (internal/filetraces), and says how many they are and their hash.
func (api *API) packBytes(ctx context.Context, item takenItem, author string, into io.Writer) (int64, string, error) {
	if item.blob == "" {
		nothing := sha256.Sum256(nil)
		return 0, hex.EncodeToString(nothing[:]), nil
	}
	copied, content, err := api.withoutTraces(ctx, item, author)
	if err != nil {
		return 0, "", err
	}
	defer content.Close()
	hash := sha256.New()
	count, err := copied.WriteTo(io.MultiWriter(into, hash))
	return count, hex.EncodeToString(hash.Sum(nil)), err
}
