package v3

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/leafen-drive/drive/store"
)

// createFile answers files.create without content: a folder, a shortcut,
// or an empty file. Content goes in through the upload path.
func (api *API) createFile(response http.ResponseWriter, request *http.Request, person member) {
	var wanted metadata
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	wanted.ask(request.URL.Query())
	// A file with no content has nothing to show a picture of.
	if wanted.ContentHints != nil {
		wanted.ContentHints.Thumbnail = nil
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	id, err := api.insertFile(ctx, tx, person, wanted, nil)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerFile(response, request, person, id, http.StatusOK, wanted.Parents...)
}

// nameOr is a name as an item keeps it — what shows of it, by the rule
// every file name is kept by (filenames.Kept), so no direction mark or
// override makes a program's name read as a document's —, or what an item is
// called whose name says nothing.
func nameOr(name, mimeType string) string {
	name = filenames.Kept(name)
	switch {
	case !blankName(name):
		return name
	case mimeType == FolderType:
		return "Untitled folder"
	}
	return "Untitled"
}

// blankName says whether a name shows nothing: spaces alone, or characters
// that draw nothing — a zero-width space, a joiner, a byte order mark —, so
// that a row would stand in a list with no name.
func blankName(name string) bool {
	return strings.TrimFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }) == ""
}

// content is an item's content as it went into the stored files.
type content struct {
	key, md5, sha256, sha1, originalName, mimeType string
	size                                           int64
	crc32c                                         uint32
	pieces                                         []piece // put now, until recorded
	// guessed is a type the request didn't give (none, or
	// application/octet-stream), read from the name or the first bytes: a
	// file's new version keeps the file's own type over it.
	guessed bool
	// locale is the workbook's this content was worked out in, "" for none;
	// nil where whoever brings it says nothing of one (workbook_locale.go).
	locale *string
	// head is its first bytes, where the request that brought it was read for them.
	head []byte
}

// usedID says whether an ID is or was an item's: one deleted for good keeps its
// own, as what is kept of it — for the administrator to bring back, for a hold or
// a retention rule — goes by it, and another by that ID was what they asked about.
// The change log, never cut, says of every item that went that it did, however
// long ago; the answer is the same whether anything of it is kept.
func usedID(ctx context.Context, q querier, id string) (used bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?1) OR EXISTS (SELECT 1 FROM changes WHERE file_id = ?1)`, id).Scan(&used)
	return used, err
}

// insertFile writes a new item from what a client wrote, with its content
// when it has some, and gives its ID.
func (api *API) insertFile(ctx context.Context, q querier, person member, wanted metadata, body *content) (string, error) {
	id := NewID()
	if wanted.ID != nil {
		if !usable.MatchString(*wanted.ID) {
			return "", invalid("The provided file ID is not usable.")
		}
		taken, err := usedID(ctx, q, *wanted.ID)
		if err != nil {
			return "", err
		}
		if taken && wanted.LeafenEditsOf != "" {
			if left, err := api.leftBefore(ctx, q, person, *wanted.ID, body); err != nil {
				return "", err
			} else if left {
				return "", errLeftBefore
			}
		}
		if taken {
			return "", &apiError{status: http.StatusConflict, reason: "duplicate", message: "A file already exists with the provided ID."}
		}
		id = *wanted.ID
	}
	beside, left, err := api.heldBeside(ctx, q, person, wanted.fileChangeWire)
	if err == nil && left {
		wanted, err = leave(ctx, q, person, beside, wanted, body)
	}
	if err != nil {
		return "", err
	}
	mimeType := "application/octet-stream"
	if body != nil && body.mimeType != "" {
		mimeType = body.mimeType
	}
	if wanted.MimeType != nil && *wanted.MimeType != "" {
		mimeType = *wanted.MimeType
	}
	if googleEditorType(mimeType) {
		return "", invalid("Leafen Drive keeps files in their own formats; it doesn't make files of type " + mimeType + ".")
	}
	if body != nil && (mimeType == FolderType || mimeType == ShortcutType) {
		return "", invalid("A folder or a shortcut has no content.")
	}
	name := "Untitled"
	if body != nil && body.originalName != "" {
		name = body.originalName
	}
	if wanted.Name != nil {
		name = *wanted.Name
	}
	name = nameOr(name, mimeType)
	if mimeType != FolderType && mimeType != ShortcutType && !wanted.carried {
		if err := api.mayMakeFiles(ctx, person.UserID); err != nil {
			return "", err
		}
	}
	parent, owner, err := api.folderOf(ctx, q, person, beside, wanted.Parents)
	if err != nil {
		return "", err
	}
	if mimeType == FolderType {
		if err := fitsBelow(ctx, q, parent, 0); err != nil {
			return "", err
		}
	}
	if err := api.oneMoreIn(ctx, q, parent); err != nil {
		return "", err
	}
	if err := api.oneMoreOf(ctx, q, owner, parent.Drive.String); err != nil {
		return "", err
	}
	var target, targetType sql.NullString
	if mimeType == ShortcutType {
		if wanted.ShortcutDetails == nil || wanted.ShortcutDetails.TargetID == "" {
			return "", invalid("A shortcut needs shortcutDetails.targetId.")
		}
		pointed, _, err := api.find(ctx, q, person, wanted.ShortcutDetails.TargetID, "reader")
		if errors.Is(err, errNotFound) {
			return "", notFound(wanted.ShortcutDetails.TargetID)
		} else if err != nil {
			return "", err
		}
		if pointed.isShortcut() {
			return "", invalid("A shortcut can't point to a shortcut.")
		}
		target = sql.NullString{String: pointed.ID, Valid: true}
		targetType = sql.NullString{String: pointed.MimeType, Valid: true}
	}
	now := Now()
	created, modified := now, now
	if wanted.CreatedTime != nil {
		if created, err = writeTime(*wanted.CreatedTime); err != nil {
			return "", err
		}
	}
	if wanted.ModifiedTime != nil {
		if modified, err = writeTime(*wanted.ModifiedTime); err != nil {
			return "", err
		}
	}
	if err := wanted.describe(); err != nil {
		return "", err
	}
	description := ""
	if wanted.Description != nil {
		description = *wanted.Description
	}
	color := ""
	if wanted.FolderColorRgb != nil && mimeType == FolderType {
		kept, ok := folderColor(*wanted.FolderColorRgb)
		if !ok {
			return "", invalid("Invalid value for folderColorRgb.")
		}
		color = kept
	}
	// A copy starts with the properties of the file it is made of, what the
	// write gives over them and without one it gives as null, as Google's
	// files.copy has them: an office workbook's locale goes with it, a
	// document's linked charts. Those names nothing new (property_items.go).
	keptProperties, keptAppProperties := sql.NullString{}, sql.NullString{}
	if of := cmp.Or(wanted.copyOf, wanted.madeOf); of != nil {
		keptProperties, keptAppProperties = of.Properties, of.AppProperties
	}
	wanted.AppProperties = body.localeAmong(wanted.AppProperties, keptAppProperties)
	properties, err := mergeProperties(keptProperties, wanted.Properties)
	if err != nil {
		return "", err
	}
	appProperties, err := mergeProperties(keptAppProperties, wanted.AppProperties)
	if err != nil {
		return "", err
	}
	if err := api.mayName(ctx, q, person, keptProperties, wanted.Properties); err != nil {
		return "", err
	}
	if err := api.mayName(ctx, q, person, keptAppProperties, wanted.AppProperties); err != nil {
		return "", err
	}
	var size, md5, sha, revision any
	if body != nil {
		size, md5, sha, revision = body.size, body.md5, body.sha256, NewID()
	} else if mimeType != FolderType && mimeType != ShortcutType {
		size = int64(0)
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO files (id, organization_id, drive_id, parent_id, name, name_key, mime_type,
		description, owner_id, created_time, modified_time, last_modifying_user_id, size, md5_checksum,
		sha256_checksum, head_revision_id, shortcut_target_id, shortcut_target_type, properties, app_properties, description_lines)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, person.organizationID, parent.Drive, parent.ID, name, store.NameKey(name), mimeType, description, nullIfEmpty(owner), created,
		modified, person.UserID, size, md5, sha, revision, target, targetType, properties, appProperties, wanted.formatted); err != nil {
		return "", err
	}
	if of := cmp.Or(wanted.copyOf, wanted.madeOf); of != nil {
		if err := cameAsWell(ctx, q, of.ID, id); err != nil {
			return "", err
		}
	}
	if err := cameWithin(ctx, q, id); err != nil {
		return "", err
	}
	if body != nil {
		if err := insertRevision(ctx, q, revision.(string), id, person, mimeType, body, modified); err != nil {
			return "", err
		}
		if err := wanted.keeps(ctx, q, id, revision.(string)); err != nil {
			return "", err
		}
		if err := keepThumbnail(ctx, q, id, wanted.thumbnail); err != nil {
			return "", err
		}
	}
	if err := wanted.keepHint(ctx, q, id); err != nil {
		return "", err
	}
	if err := keepState(ctx, q, id, person.UserID, "modified_by_me_time", modified); err != nil {
		return "", err
	}
	// Whoever makes, uploads or copies a file has it as one they viewed then.
	if !wanted.carried && !wanted.unseen {
		viewed := now
		if wanted.ViewedByMeTime != nil {
			if viewed, err = writeTime(*wanted.ViewedByMeTime); err != nil {
				return "", err
			}
		}
		if err := keepState(ctx, q, id, person.UserID, "viewed_by_me_time", viewed); err != nil {
			return "", err
		}
	}
	if !parent.Drive.Valid && mimeType != ShortcutType && !wanted.quiet && beside == nil {
		if err := api.applyGeneralAccessDefault(ctx, q, person, id); err != nil {
			return "", err
		}
	}
	if wanted.Starred != nil && *wanted.Starred {
		if err := keepState(ctx, q, id, person.UserID, "starred", 1); err != nil {
			return "", err
		}
	}
	if color != "" {
		if err := keepState(ctx, q, id, person.UserID, "folder_color_rgb", color); err != nil {
			return "", err
		}
	}
	if person.run != nil {
		if err := putInPlace(ctx, q, person.run, id, wanted.waits); err != nil {
			return "", err
		}
	}
	made := &file{ID: id, Name: name, MimeType: mimeType, Parent: sql.NullString{String: parent.ID, Valid: true}, Drive: parent.Drive}
	how := map[string]any{"new": map[string]any{}}
	if body != nil {
		how = map[string]any{"upload": map[string]any{}}
	}
	if wanted.copyOf != nil {
		if !wanted.copyOf.ofApp {
			how = map[string]any{"copy": map[string]any{"originalObject": driveItemRef(wanted.copyOf.ID, wanted.copyOf.Name)}}
		}
		if err := writeLog(ctx, q, happened(person, wanted.copyOf, "source_copy", map[string]any{"new_value": name})); err != nil {
			return "", err
		}
	}
	if wanted.LeafenEditsOf != "" {
		copied, err := api.editsApart(ctx, q, person, wanted.LeafenEditsOf)
		if err != nil {
			return "", err
		}
		if left {
			copied["originalObject"] = driveItemRef(beside.ID, beside.Name)
		}
		how = map[string]any{"copy": copied}
	}
	if err := api.record(ctx, q, person, made, "create", how); err != nil {
		return "", err
	}
	if err := api.classify(ctx, q, parent.Drive.String, owner, "?", id); err != nil {
		return "", err
	}
	if beside != nil {
		if err := api.holdAs(ctx, q, person, beside, id, left); err != nil {
			return "", err
		}
	}
	if err := api.limitNew(ctx, q, person, id, wanted); err != nil {
		return "", err
	}
	return id, noteChange(ctx, q, id)
}

// editsApart is what the history of a new file keeps of the file it was made
// of (its create.copy) where it holds what its maker changed there, kept
// apart as another version had come in or it was no longer theirs to change:
// that it does, and that file, unless its maker doesn't read it any more.
func (api *API) editsApart(ctx context.Context, q querier, person member, of string) (map[string]any, error) {
	copied := map[string]any{"leafenEdits": true}
	from, _, err := api.find(ctx, q, person, of, "reader")
	var refusal *apiError
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.Is(err, errAppManages) || errors.As(err, &refusal) {
		return copied, nil
	}
	if err == nil {
		from, err = api.copiedAs(ctx, q, person, from)
	}
	if err == nil && !from.ofApp {
		copied["originalObject"] = driveItemRef(from.ID, from.Name)
	}
	return copied, err
}

// insertRevision keeps a version of an item's content, with the name it came
// under as every file name is kept (filenames.Kept): a version's download
// goes by it. It has the locale the file has now (applyUpdate).
func insertRevision(ctx context.Context, q querier, id, fileID string, person member, mimeType string, body *content, modified string) error {
	ref, err := recordContent(ctx, q, body)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO revisions (id, file_id, modified_time, last_modifying_user_id,
		mime_type, size, md5_checksum, sha256_checksum, sha1_checksum, original_filename, blob, received_time, locale) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, `+localeOfFile+`)`,
		id, fileID, modified, person.UserID, mimeType, body.size, body.md5, body.sha256, nullIfEmpty(body.sha1), nullIfEmpty(filenames.Kept(body.originalName)), ref, Now(), fileID)
	if err != nil {
		return err
	}
	if err := wantParts(ctx, q, fileID, mimeType); err != nil {
		return err
	}
	return wantMedia(ctx, q, ref, mimeType)
}

// keeps keeps the version a write made for good where it asks so.
func (wanted *metadata) keeps(ctx context.Context, q querier, fileID, revision string) error {
	if !wanted.keepForever {
		return nil
	}
	if err := mayKeepAnother(ctx, q, fileID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE revisions SET keep_forever = 1 WHERE id = ?`, revision)
	return err
}

func nullIfEmpty(text string) any {
	if text == "" {
		return nil
	}
	return text
}

// answerFile answers an item's resource with the fields asked for; named are
// the folders the request itself named (asksOf).
func (api *API) answerFile(response http.ResponseWriter, request *http.Request, person member, id string, status int, named ...string) {
	item, role, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = defaultFileFields
	}
	resource, err := api.resourceOf(request.Context(), person, item, role, api.rolesOf(api.store.DB(), person).asksOf(named...))
	if err == nil {
		err = api.addLabels(request.Context(), person, request.URL.Query().Get("includeLabels"), []*fileWire{resource})
	}
	if err == nil {
		err = api.addAccess(request.Context(), person, fields, "", []*file{item}, []*fileWire{resource})
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFieldsStatus(response, status, fields, resource)
}
