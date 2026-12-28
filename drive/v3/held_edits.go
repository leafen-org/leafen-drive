package v3

import (
	"context"
	"errors"
)

// heldBeside is the file a new one is kept as, where it holds what its maker
// changed in one they may change and may not take (editsUntaken), nil for
// none: another version had come in meanwhile, or their save goes in a copy.
// All the file has is in it, so it is no copy of theirs to have: it stays
// where the file is, its owner's and under what holds for it, and they go on
// changing it as they did the file. An editor who asks for one puts no more
// on its owner than a version they save of the file does. One who may no
// longer change the file leaves it there (left, held_left.go), or is refused.
func (api *API) heldBeside(ctx context.Context, q querier, person member, wanted fileChangeWire) (beside *file, left bool, err error) {
	if wanted.LeafenEditsOf == "" {
		return nil, false, nil
	}
	from, role, err := api.find(ctx, q, person, wanted.LeafenEditsOf, "writer")
	var refusal *apiError
	switch {
	case errors.Is(err, errAppManages):
		return nil, false, nil
	case errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) || errors.As(err, &refusal):
		return api.leftBeside(ctx, q, person, wanted)
	case err != nil:
		return nil, false, err
	case mayTakeContent(from, role) || !from.Parent.Valid:
		return nil, false, nil
	}
	return from, false, nil
}

// folderOf is the folder a new item goes in, and who owns it there, "" for
// no one in a shared drive: beside the file it is kept as (heldBeside),
// whether or not its maker may add to that folder, or as parentFor has it.
func (api *API) folderOf(ctx context.Context, q querier, person member, beside *file, parents []string) (*file, string, error) {
	if beside == nil {
		parent, err := api.parentFor(ctx, q, person, parents)
		if err != nil || parent.Drive.Valid {
			return parent, "", err
		}
		return parent, person.UserID, nil
	}
	parent, err := loadFile(ctx, q, person, beside.Parent.String)
	return parent, beside.Owner.String, err
}

// holdAs puts a file just made under all that holds for the one it is kept
// as: its owner's limits, its labels, and what the data protection rules
// found in it, which they look for in the new one by themselves later. Its
// maker changes it, by the role they have there or one of its own, unless
// they left it.
func (api *API) holdAs(ctx context.Context, q querier, person member, beside *file, id string, left bool) error {
	for _, statement := range []string{
		`UPDATE files SET (copy_requires_writer_permission, download_restricted_for_writers, writers_can_share) = (
			SELECT s.copy_requires_writer_permission, s.download_restricted_for_writers, s.writers_can_share FROM files s WHERE s.id = ?1) WHERE id = ?2`,
		`DELETE FROM file_label_values WHERE file_id = ?2 AND label_id IN (SELECT label_id FROM file_labels WHERE file_id = ?1)`,
		`INSERT INTO file_labels (file_id, label_id, applied_by, applied_time) SELECT ?2, label_id, applied_by, applied_time FROM file_labels WHERE file_id = ?1
			ON CONFLICT (file_id, label_id) DO UPDATE SET applied_by = excluded.applied_by, applied_time = excluded.applied_time`,
		`INSERT INTO file_label_values (file_id, label_id, field_id, seq, value) SELECT ?2, label_id, field_id, seq, value FROM file_label_values WHERE file_id = ?1`,
		`INSERT INTO protection_findings (file_id, rule_id, found, holds, told, time) SELECT ?2, rule_id, found, holds, 0, time FROM protection_findings WHERE file_id = ?1 AND holds = 1`,
	} {
		if _, err := q.ExecContext(ctx, statement, beside.ID, id); err != nil {
			return err
		}
	}
	if left {
		return nil
	}
	made, err := loadFile(ctx, q, person, id)
	if err != nil {
		return err
	}
	if role, err := api.role(ctx, q, person, made); err != nil || atLeast(role, "writer") {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time) VALUES (?, ?, 'user', 'writer', ?, ?)`, NewID(), id, person.UserID, Now())
	return err
}
