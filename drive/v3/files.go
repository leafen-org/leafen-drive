package v3

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"time"
)

// querier is the database or a transaction on it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// file is an item's row, with what the person asking keeps about it.
type file struct {
	ID, Name, MimeType, Description, Created, Modified string

	Parent, Drive, Owner, LastModifier, MD5, SHA256, HeadRevision sql.NullString
	// Color is a folder's as the person asking has it: the one they gave it, or
	// the one it had for everyone before each person had their own.
	ShortcutTarget, Color, Properties, AppProperties sql.NullString
	Size                                             sql.NullInt64
	// KeptBytes is what the earlier versions that stay for good take (store usageWhole).
	KeptBytes                                                    int64
	Version                                                      int64
	Trashed, ExplicitlyTrashed, WritersCanShare, CopyNeedsWriter bool
	InheritedOff, WritersRestricted                              bool
	// Rules are its shared drive's settings that hold for it.
	Rules driveRules

	Starred, Removed                              bool
	ViewedByMe, ModifiedByMe, SharedAt, SpamSince sql.NullString

	OwnerName, OwnerEmail, ModifierName, ModifierEmail string
	OriginalName, TargetType                           sql.NullString
	Shared                                             bool

	TrashedTime, Trasher, TrasherName, TrasherEmail, Restrictions sql.NullString

	// Thumbnail is its small picture, as far as one was made (thumbnails.go).
	Thumbnail thumbnail
	// DescriptionLines is its description with its formatting, where it has any (description.go),
	// Signatures how the signatures asked of it stand, where any are, and ParentOwner whose the
	// folder it is in is, where that is a person's.
	DescriptionLines, Signatures, ParentOwner sql.NullString
	// Pages is how far its pages for who may only see it are (seen_office.go).
	Pages int
	// Searched is how much of the file's text the search has when it isn't
	// all of it: "partial", its start, or "unread", none.
	Searched sql.NullString
	// Media is what its content says of itself (media.go), SHA1 its content's,
	// and Sharer who shared it with the person.
	Media, SHA1, Sharer, SharerName, SharerEmail sql.NullString
	// ofApp is set for an app's file a copy is made of (copiedAs).
	ofApp bool
	// openedBy is who could open it before a change of its sharing that is
	// under way (readOpenedBy), for the log.
	openedBy string
}

// sharedSelect says whether an item is shared, the API's "shared": open to
// anyone but its owner. In a person's drive that is whom it, or a folder above
// it up to one that limits its access, was given to and the access hasn't
// ended, and whoever owns such a folder, who edits what others put in it; a
// shared drive's items count only what is given on them
// (hasAugmentedPermissions reads it so).
const sharedSelect = `(EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = f.id AND ` + toOther + `)
	OR f.drive_id IS NULL AND f.inherited_permissions_disabled = 0 AND EXISTS (
		WITH RECURSIVE up(id, owner, cut) AS (SELECT a.id, a.owner_id, a.inherited_permissions_disabled FROM files a WHERE a.id = f.parent_id
			UNION ALL SELECT a.id, a.owner_id, a.inherited_permissions_disabled FROM up JOIN files u ON u.id = up.id JOIN files a ON a.id = u.parent_id
			WHERE up.cut = 0)
		SELECT 1 FROM up WHERE up.owner <> f.owner_id OR EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = up.id AND ` + toOther + `)))`

// toOther is a permission p that lets in someone who isn't the owner of the
// item f, and hasn't ended.
const toOther = `(p.user_id IS NULL OR p.user_id IS NOT f.owner_id) AND (p.expiration_time IS NULL OR p.expiration_time > strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))`

// fileColumns are an item's own, and what its drive and the rules found on it
// limit: all that says who has it and what they may do with it. Many items
// asked that of alone are read by these (itemsInside).
const fileColumns = `f.id, f.name, f.mime_type, f.description, f.created_time, f.modified_time,
	f.parent_id, f.drive_id, f.owner_id, f.last_modifying_user_id, f.md5_checksum, f.sha256_checksum,
	f.head_revision_id, f.shortcut_target_id, f.properties, f.app_properties, f.size,
	f.version, f.trashed, f.explicitly_trashed, f.writers_can_share, f.copy_requires_writer_permission,
	f.inherited_permissions_disabled, f.download_restricted_for_writers,
	` + rulesOfDrive + `,
	f.trashed_time, f.trashing_user_id, f.content_restrictions, f.kept_bytes, f.description_lines,
	(SELECT a.owner_id FROM files a WHERE a.id = f.parent_id)`

func (item *file) columns() []any {
	return []any{&item.ID, &item.Name, &item.MimeType, &item.Description, &item.Created, &item.Modified,
		&item.Parent, &item.Drive, &item.Owner, &item.LastModifier, &item.MD5, &item.SHA256,
		&item.HeadRevision, &item.ShortcutTarget, &item.Properties, &item.AppProperties, &item.Size,
		&item.Version, &item.Trashed, &item.ExplicitlyTrashed, &item.WritersCanShare, &item.CopyNeedsWriter,
		&item.InheritedOff, &item.WritersRestricted, &item.Rules,
		&item.TrashedTime, &item.Trasher, &item.Restrictions, &item.KeptBytes, &item.DescriptionLines, &item.ParentOwner}
}

// fileSelect reads files as scanFile takes them: their columns, and what is
// shown with them. Its one argument is the person whose state joins in.
const fileSelect = `SELECT ` + fileColumns + `,
	COALESCE(s.folder_color_rgb, f.folder_color_rgb),
	COALESCE(s.starred, 0), COALESCE(s.removed, 0), s.viewed_by_me_time, s.modified_by_me_time, s.shared_with_me_time, s.spam_time,
	COALESCE(m.display_name, ''), COALESCE(m.email_address, ''),
	COALESCE(lm.display_name, ''), COALESCE(lm.email_address, ''),
	(SELECT r.original_filename FROM revisions r WHERE r.id = f.head_revision_id),
	COALESCE((SELECT t.mime_type FROM files t WHERE t.id = f.shortcut_target_id), f.shortcut_target_type),
	` + sharedSelect + `,
	tm.display_name, tm.email_address,
	(SELECT CASE WHEN t.failed <> 0 THEN 'unread' WHEN t.cut <> 0 THEN 'partial' END FROM file_texts t
		WHERE t.file_id = f.id AND t.revision_id = f.head_revision_id),` + thumbnailSelect + `,
	` + seenPagesSelect + `,
	(SELECT n.facts FROM revisions r JOIN media_facts n ON n.blob = r.blob WHERE r.id = f.head_revision_id),
	(SELECT r.sha1_checksum FROM revisions r WHERE r.id = f.head_revision_id),
	s.sharing_user_id, sm.display_name, sm.email_address,
	(SELECT q.status FROM signature_requests q WHERE q.file_id = f.id)
	FROM files f
	LEFT JOIN file_user_state s ON s.file_id = f.id AND s.user_id = ?
	LEFT JOIN members m ON m.user_id = f.owner_id
	LEFT JOIN members lm ON lm.user_id = f.last_modifying_user_id
	LEFT JOIN members tm ON tm.user_id = f.trashing_user_id
	LEFT JOIN members sm ON sm.user_id = s.sharing_user_id`

type scanner interface{ Scan(...any) error }

// isDriveTop says whether the item is a shared drive's top folder, whose
// permissions are the drive's members.
func (item *file) isDriveTop() bool {
	return item.Drive.Valid && item.ID == item.Drive.String
}

func scanFile(row scanner) (*file, error) {
	var item file
	err := row.Scan(append(item.columns(), &item.Color,
		&item.Starred, &item.Removed, &item.ViewedByMe, &item.ModifiedByMe, &item.SharedAt, &item.SpamSince,
		&item.OwnerName, &item.OwnerEmail, &item.ModifierName, &item.ModifierEmail,
		&item.OriginalName, &item.TargetType, &item.Shared,
		&item.TrasherName, &item.TrasherEmail, &item.Searched,
		&item.Thumbnail.made, &item.Thumbnail.width, &item.Thumbnail.height, &item.Pages,
		&item.Media, &item.SHA1, &item.Sharer, &item.SharerName, &item.SharerEmail,
		&item.Signatures)...)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// loadFile reads one item for a person; "root" is their My Drive. It
// doesn't ask whether they may see it: the methods ask role.
func loadFile(ctx context.Context, q querier, person member, id string) (*file, error) {
	if id == "root" {
		id = person.rootFolderID
	}
	return scanFile(q.QueryRowContext(ctx, fileSelect+` WHERE f.id = ?`, person.UserID, id))
}

// isFolder and isShortcut say what kind of item it is.
func (item *file) isFolder() bool   { return item.MimeType == FolderType }
func (item *file) isShortcut() bool { return item.MimeType == ShortcutType }

// named is the item by its name and kind alone.
func (item *file) named() fileNamedWire {
	return fileNamedWire{Kind: "drive#file", ID: item.ID, Name: item.Name, MimeType: item.MimeType}
}

// NewID is a new item ID: random, URL-safe and as long as the Drive API's, so
// it says nothing of where the item sits or when it was made.
func NewID() string {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes)
}

// Now is the time as the API writes times, in UTC to the millisecond.
func Now() string {
	return time.Now().UTC().Format(timeLayout)
}

const timeLayout = "2006-01-02T15:04:05.000Z"
