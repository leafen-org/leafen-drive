package v3

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What came into the drive from outside, by a link of another Leafen's: each
// item says so of itself (origin_source, broughtFrom), and a copy of one says it
// as well. An agent that reads one asks its person before it sends anything
// outside; the server asks which did, and what a request of an agent's reads
// (app.Service's AgentReads and AgentNames).

// cameByLink is a file, by its alias, that came so.
func cameByLink(file string) string { return file + `.origin_source GLOB 'link:*'` }

// cameAsWell has an item made of another say it came as that one did.
func cameAsWell(ctx context.Context, q querier, from, made string) error {
	_, err := q.ExecContext(ctx, `UPDATE files SET origin_source = source.origin_source FROM files AS source
		WHERE files.id = ? AND source.id = ? AND `+cameByLink("source"), made, from)
	return err
}

// cameOver has an item given the content of another, where it stood already,
// say it came as that one did: what it says from then on is that one's. One
// that says it was taken from another app stays, as cameWithin leaves it.
func cameOver(ctx context.Context, q querier, from, onto string) error {
	_, err := q.ExecContext(ctx, `UPDATE files SET origin_source = source.origin_source FROM files AS source
		WHERE files.id = ? AND source.id = ? AND files.origin_source IS NULL AND `+cameByLink("source"), onto, from)
	return err
}

// cameWithin has an item the server puts in from another service of its own say
// it came from outside where it did there: a page's file saved here, or a sheet
// one gave a row to. One that says it was taken from another app stays: that is
// how it is found again when more is taken from there.
func cameWithin(ctx context.Context, q querier, made string) error {
	of, carried := bringin.Carried(ctx)
	if !carried {
		return nil
	}
	_, err := q.ExecContext(ctx, `UPDATE files SET origin_source = ? WHERE id = ? AND origin_source IS NULL`, broughtFrom(of), made)
	return err
}

// BringCame are those of some items that came by a link, a shortcut to one too
// (bringin.Service's Came). A list may be asked for with no ID in it (fields),
// so one is found by its name or description as well.
func (api *API) BringCame(ctx context.Context, by account.Identity, _ []bringin.PartIn, given bringin.Asked) ([]bringin.Came, error) {
	asked, err := json.Marshal(given.IDs)
	if err != nil {
		return nil, err
	}
	names, err := json.Marshal(given.Names)
	if err != nil {
		return nil, err
	}
	came := []bringin.Came{}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT f.id, CASE WHEN `+cameByLink("f")+` THEN f.origin_source ELSE t.origin_source END, f.name, f.description
		FROM json_each(?1) j CROSS JOIN files f ON f.id = j.value LEFT JOIN files t ON t.id = f.shortcut_target_id
		WHERE `+cameByLink("f")+` OR `+cameByLink("t")+`
		UNION SELECT f.id, f.origin_source, f.name, f.description FROM files f
		WHERE json_array_length(?2) > 0 AND `+cameByLink("f")+` AND (f.name IN (SELECT value FROM json_each(?2)) OR f.description IN (SELECT value FROM json_each(?2)))`,
		string(asked), string(names))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		one := bringin.Came{Shown: []string{"", ""}}
		if err := rows.Scan(&one.ID, &one.Of, &one.Shown[0], &one.Shown[1]); err != nil {
			return nil, err
		}
		one.Of = strings.TrimPrefix(one.Of, broughtFrom(""))
		came = append(came, one)
	}
	if err := rows.Err(); err != nil || by.UserID == "" || len(came) == 0 {
		return came, err
	}
	person, err := api.memberOf(ctx, by.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return came, nil
	} else if err != nil {
		return nil, err
	}
	for index := range came {
		if item, _, err := api.find(ctx, api.store.DB(), person, came[index].ID, "reader"); err == nil {
			came[index].Name = item.Name
		}
	}
	return came, nil
}

// AgentReads says how much of the items a request names, or its answer has, it
// gives an agent the words of: a list of files, one's record and what a change
// answers have their names alone, unless a picture of their first page is asked
// for with them, which opens by its address. A download that packs several gives
// those it names.
func AgentReads(request *http.Request) account.Reading {
	path, query := strings.TrimRight(request.URL.Path, "/"), request.URL.Query()
	if strings.HasPrefix(path+"/", DavRoot) {
		if request.Method == http.MethodGet {
			return account.ReadsNamed
		}
		return account.ReadsNames
	}
	if fields := query.Get("fields"); strings.Contains(fields, "*") || strings.Contains(fields, "thumbnail") {
		return account.ReadsAll
	}
	// Each call of a batch is asked about as one that comes alone.
	for _, root := range []string{UploadRoot, UploadAlias, BatchPath, BatchAlias} {
		if strings.HasPrefix(path, root) {
			return account.ReadsNames
		}
	}
	rest, ours := strings.CutPrefix(path, Root)
	parts := strings.Split(rest, "/")
	switch {
	case !ours:
		return account.ReadsAll
	case parts[0] == "changes", parts[0] == "drives", parts[0] == "about", parts[0] == "channels":
		return account.ReadsNames
	case parts[0] != "files":
		return account.ReadsAll
	case path == filesArchivePath:
		return account.ReadsNamed
	case len(parts) <= 2 && query.Get("alt") != "media", len(parts) > 2 && (parts[2] == "copy" || parts[2] == "permissions"):
		return account.ReadsNames
	}
	return account.ReadsAll
}

// AgentNames are the items a request reads and names otherwise than by their
// IDs: a file by its path on the disk, and what came by a link among all that is
// packed to download — a folder's, or the person's whole drive.
func (api *API) AgentNames(request *http.Request) ([]string, error) {
	path := strings.TrimRight(request.URL.Path, "/")
	packs := path == filesArchivePath
	if !strings.HasPrefix(path, DavRoot) && !packs && path != TakeoutPath {
		return nil, nil
	}
	identity, ok := account.FromRequest(request)
	if !ok {
		return nil, nil
	}
	ctx := request.Context()
	person, err := api.join(ctx, identity)
	if errors.As(err, new(*apiError)) {
		// The handler refuses them in its own words.
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if packs || path == TakeoutPath {
		return api.cameAmongPacked(ctx, person, request, packs)
	}
	segments := davSegments(request.URL.Path)
	if len(segments) < 2 {
		return nil, nil
	}
	node, found, err := api.davResolve(ctx, api.store.DB(), person, segments)
	switch {
	case errors.As(err, new(*apiError)), errors.Is(err, errNotFound), errors.Is(err, errInsufficient), errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	case !found || node.kind != "item":
		return nil, nil
	}
	return []string{node.item.ID}, nil
}

// cameAmongPacked is one that came by a link among what a request packs to
// download: the items its body names and all in them, or all of the person's.
func (api *API) cameAmongPacked(ctx context.Context, person member, request *http.Request, picked bool) ([]string, error) {
	from, asked := `SELECT id FROM files WHERE owner_id = ?`, person.UserID
	if picked {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			return nil, err
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		var wanted archiveRequestWire
		if err := readJSON(bytes.NewReader(body), &wanted); err != nil {
			// The handler refuses it in its own words.
			return nil, nil
		}
		ids, err := json.Marshal(wanted.FileIDs)
		if err != nil {
			return nil, err
		}
		from, asked = `SELECT value FROM json_each(?)`, string(ids)
	}
	id := ""
	err := api.store.DB().QueryRowContext(ctx, `WITH RECURSIVE inside(id) AS (`+from+`
			UNION SELECT f.id FROM inside JOIN files AS f ON f.parent_id = inside.id)
		SELECT f.id FROM inside JOIN files AS f ON f.id = inside.id WHERE `+cameByLink("f")+` LIMIT 1`, asked).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return []string{id}, err
}
