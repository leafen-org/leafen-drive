package v3

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/account"
)

// What goes into a shared drive is the drive's from then on, and no longer its
// owner's. Where someone else moves it — an editor, as far as the organization
// lets editors —, the owner keeps it all the same: they edit it as before, by a
// permission of their own where the drive doesn't make them its editor already,
// and are told. Where the drive would keep them out whatever they were given,
// as one that keeps to its members does, it doesn't go there.

// ownedItem is an item someone other than whoever moves it owns.
type ownedItem struct {
	id, owner string
	folder    bool
}

// ownedByOthers are the items other people than the person own of an item and
// all it holds, each before what is in it.
func ownedByOthers(ctx context.Context, q querier, person member, item *file) ([]ownedItem, error) {
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE inside(id, depth) AS (SELECT ?, 0
		UNION ALL SELECT f.id, inside.depth + 1 FROM files f JOIN inside ON f.parent_id = inside.id WHERE inside.depth < ?)
		SELECT f.id, f.owner_id, f.mime_type = ? FROM inside JOIN files f ON f.id = inside.id
		WHERE f.owner_id IS NOT NULL AND f.owner_id <> ? ORDER BY inside.depth, f.id`, item.ID, maxDepth, FolderType, person.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var others []ownedItem
	for rows.Next() {
		var one ownedItem
		if err := rows.Scan(&one.id, &one.owner, &one.folder); err != nil {
			return nil, err
		}
		others = append(others, one)
	}
	return others, rows.Err()
}

// othersMayGo refuses moving a folder into a shared drive while it holds an
// item someone else owns that the mover couldn't move there on its own.
func (api *API) othersMayGo(ctx context.Context, q querier, person member, folder *file, others []ownedItem) error {
	others = slices.DeleteFunc(slices.Clone(others), func(one ownedItem) bool { return one.id == folder.ID })
	if len(others) == 0 {
		return nil
	}
	refused := forbidden("insufficientFilePermissions",
		"This folder holds items other people own, which only their owners can move into a shared drive.")
	allowed, err := api.editorsMoveIntoSharedDrives(ctx, person.UserID)
	if err != nil || !allowed {
		if err == nil {
			err = refused
		}
		return err
	}
	for _, one := range others {
		other, err := loadFile(ctx, q, person, one.id)
		if err != nil {
			return err
		}
		role, err := api.role(ctx, q, person, other)
		if err != nil {
			return err
		}
		if !atLeast(role, "writer") {
			return refused
		}
	}
	return nil
}

// ownersKeep leaves those whose items the person moved into a shared drive
// their editors: a folder's owner a content manager of what is in it, as its
// editors are there (rolesAcross). It is asked once the items are the drive's,
// and refuses the move where the drive keeps one of them out. Each owner is told
// once, of what was moved or, where they don't see that, of the first of theirs.
func (api *API) ownersKeep(ctx context.Context, q querier, person member, item *file, others []ownedItem) error {
	asked, now := map[string]*roles{}, Now()
	for _, one := range others {
		theirs, met := asked[one.owner]
		if !met {
			theirs = api.rolesOf(q, member{Identity: account.Identity{UserID: one.owner}, organizationID: person.organizationID})
			asked[one.owner] = theirs
		}
		held, err := theirs.on(ctx, one.id)
		if err != nil {
			return err
		}
		if !atLeast(held.role, "writer") {
			role := "writer"
			if one.folder {
				role = "fileOrganizer"
			}
			if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE file_id = ? AND type = 'user' AND user_id = ?`, one.id, one.owner); err != nil {
				return err
			}
			if _, err := q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time) VALUES (?, ?, 'user', ?, ?, ?)`,
				NewID(), one.id, role, one.owner, now); err != nil {
				return err
			}
			delete(theirs.held, one.id)
			if held, err = theirs.on(ctx, one.id); err != nil {
				return err
			}
			if !atLeast(held.role, "writer") {
				return errOwnerLeftOut
			}
			if err := showShared(ctx, q, one.id, person.UserID, []string{one.owner}, now); err != nil {
				return err
			}
		}
		if met {
			continue
		}
		about := one.id
		if whole, err := theirs.on(ctx, item.ID); err != nil {
			return err
		} else if whole.role != "" {
			about = item.ID
		}
		if err := tell(ctx, q, notice{user: one.owner, kind: "moved", file: about, actor: person.UserID}); err != nil {
			return err
		}
	}
	return nil
}

// errOwnerLeftOut refuses moving someone's item into a shared drive that would
// keep them from it.
var errOwnerLeftOut = forbidden("ownerLeftOut", "The owner of an item can't open what is in this shared drive, so it can't be moved here for them. "+
	"Add them as a member of the drive first, or ask them to move it themselves.")
