package v3

// The admin console's ownership transfer (admin.go), as Google's Data
// Transfer API does it.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-drive/drive/store"
)

// insertTransfer moves all of a person's files in My Drive to another person:
// the files the old owner kept at the top of their My Drive go into a folder
// named for them in the new owner's, the rest stay where they are; the old
// owner keeps editing them. What they had put in the trash stays theirs, in
// their trash: nobody else reads what they threw away. Both are told.
func (api *API) insertTransfer(response http.ResponseWriter, request *http.Request, person member) {
	var wanted dataTransferInsertWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	receiver, err := api.receiver(ctx, wanted.OldOwnerUserID, wanted.NewOwnerUserID)
	if err == nil {
		// One who never opened the drive has a My Drive from here on, to take the files.
		_, err = api.join(ctx, receiver)
	}
	folder, moved := "", 0
	if err == nil {
		folder, moved, err = api.transferInTurns(ctx, person, wanted.OldOwnerUserID, wanted.NewOwnerUserID)
	}
	if err == nil && moved > 0 {
		err = api.tellTransfer(ctx, person, wanted.OldOwnerUserID, receiver, folder)
	}
	var refused *apiError
	if errors.As(err, &refused) {
		writeFailure(response, err)
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.tellLog(ctx, "TRANSFER_DOCUMENT_OWNERSHIP", "USER_EMAIL", api.addressOf(ctx, wanted.OldOwnerUserID), "NEW_VALUE", receiver.Email)
	writeJSON(response, http.StatusOK, written(dataTransferWire{Kind: "admin#datatransfer#DataTransfer", ID: NewID(),
		OldOwnerUserID: wanted.OldOwnerUserID, NewOwnerUserID: wanted.NewOwnerUserID, RequestTime: Now(),
		OverallTransferStatusCode: "completed", ApplicationDataTransfers: []applicationDataTransferWire{{
			ApplicationID: "drive", ApplicationTransferStatus: "completed",
			ApplicationTransferParams: []applicationTransferParamWire{{Key: "PRIVACY_LEVEL", Value: []string{"PRIVATE", "SHARED"}}}}},
		LeafenFilesTransferred: moved}))
}

// tellTransfer tells both people of a transfer, in the drive and by their mail
// and push settings: the new owner that the folder of it is theirs, and the old
// one that their files are the new owner's now.
func (api *API) tellTransfer(ctx context.Context, person member, oldOwner string, receiver account.Identity, folder string) error {
	db := api.store.DB()
	if err := tell(ctx, db, notice{user: receiver.UserID, kind: "share", file: folder, actor: person.UserID, role: "owner"}); err != nil {
		return err
	}
	return tell(ctx, db, notice{user: oldOwner, kind: "handedOver", file: folder, actor: person.UserID, message: cmp.Or(receiver.Name, receiver.Email)})
}

// receiver is who a transfer's files go to, refusing one that couldn't be
// made: from and to the same person or no one, from someone who has no
// files or whom a legal hold names, to no account that may act, or to someone
// who can't have them (mayOwn).
func (api *API) receiver(ctx context.Context, oldOwner, newOwner string) (account.Identity, error) {
	none := account.Identity{}
	if oldOwner == "" || newOwner == "" || oldOwner == newOwner {
		return none, invalid("A transfer needs two different people: oldOwnerUserId and newOwnerUserId.")
	}
	var opened bool
	if err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE user_id = ?)`, oldOwner).Scan(&opened); err != nil {
		return none, err
	}
	if !opened {
		return none, invalid("The person whose files go (oldOwnerUserId) has none: they never opened Leafen Drive.")
	}
	if err := api.notHeld(ctx, oldOwner); err != nil {
		return none, err
	}
	if api.checks.Accounts == nil {
		return none, errors.New("drive: the server gives no accounts")
	}
	people, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{newOwner}, Most: 1})
	if err != nil {
		return none, err
	}
	if len(people) == 0 || people[0].Suspended {
		return none, errReceiverOff
	}
	// The trash stays.
	var bytes int64
	if err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(SUM(bytes - trashed_bytes), 0) FROM usage WHERE owner_id = ? AND drive_id = ''`, oldOwner).
		Scan(&bytes); err != nil {
		return none, err
	}
	if short, err := api.mayOwn(ctx, api.store.DB(), newOwner, bytes); err != nil {
		return none, err
	} else if short > 0 {
		return none, receiverFull(strconv.FormatInt(short, 10))
	}
	return account.Identity{UserID: people[0].UserID, Name: people[0].Name, Email: people[0].Email}, nil
}

// transferTurn and transferMost are how many items one write of a transfer
// touches: the fewest while others wait for the drive and the most alone
// (pace), so giving a large drive away never holds the drive's one
// connection from them, and what moved stays moved if it stops — the same
// transfer again moves only what's left.
const (
	transferTurn = 200
	transferMost = 3200
)

// transferInTurns gives all of one member's My Drive items to another but for
// their trash, in short writes, and says how many went, and into which folder.
// First what they had put in the trash from a folder of theirs goes to the top
// of their My Drive, so that nobody finds it by the folder; and, while every
// item's folder still says whose it was, the old owner keeps editing each item
// they had in a folder not theirs (a grant of its own); then the items change
// hands, a turn at a time, those at the top of the old owner's My Drive going
// into a folder named for them in the new owner's, the rest staying where they
// are. Each is told in its activity as given by person, the administrator.
func (api *API) transferInTurns(ctx context.Context, person member, oldOwner, newOwner string) (folder string, moved int, err error) {
	db, counted, organizationID := api.store.DB(), &api.requests, person.organizationID
	var oldRoot, oldEmail, newRoot string
	err = db.QueryRowContext(ctx, `SELECT root_folder_id, email_address FROM members WHERE user_id = ? AND organization_id = ?`,
		oldOwner, organizationID).Scan(&oldRoot, &oldEmail)
	if err == nil {
		err = db.QueryRowContext(ctx, `SELECT root_folder_id FROM members WHERE user_id = ? AND organization_id = ? AND left_time IS NULL`,
			newOwner, organizationID).Scan(&newRoot)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, invalid("Both people must be members of the organization who have opened Leafen Drive.")
	}
	if err != nil {
		return "", 0, err
	}
	now := Now()
	turns := newPace(ctx, db, counted, transferTurn, transferMost)
	if err := api.trashStays(ctx, turns, oldOwner, oldRoot); err != nil {
		return "", 0, err
	}
	// The grants, a turn at a time by id.
	for after := ""; ; {
		if after != "" {
			if err := turns.next(ctx); err != nil {
				return "", 0, err
			}
		}
		size := turns.size()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return "", 0, err
		}
		var last string
		var granted int
		err = func() error {
			rows, err := tx.QueryContext(ctx, `SELECT f.id FROM files f WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 0 AND f.id <> ? AND f.id > ?
				AND f.parent_id IS NOT NULL AND f.parent_id <> ?
				AND NOT EXISTS (SELECT 1 FROM files p WHERE p.id = f.parent_id AND p.owner_id = ?)
				ORDER BY f.id LIMIT ?`, oldOwner, oldRoot, after, oldRoot, oldOwner, size)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				if _, err := tx.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time)
					SELECT ?, ?, 'user', 'writer', ?, ? WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE file_id = ? AND type = 'user' AND user_id = ?)`,
					NewID(), id, oldOwner, now, id, oldOwner); err != nil {
					return err
				}
				last = id
			}
			granted = len(ids)
			return nil
		}()
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return "", 0, err
		}
		if granted < size {
			break
		}
		after = last
	}
	// The items change hands.
	for {
		if moved > 0 {
			if err := turns.next(ctx); err != nil {
				return folder, moved, err
			}
		}
		size := turns.size()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return folder, moved, err
		}
		turn, err := func() (int, error) {
			rows, err := tx.QueryContext(ctx, `SELECT f.id, f.parent_id, f.name, f.mime_type, COALESCE(p.role, '') FROM files f
				LEFT JOIN permissions p ON p.file_id = f.id AND p.type = 'user' AND p.user_id = ?
				WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 0 AND f.id <> ? LIMIT ?`, newOwner, oldOwner, oldRoot, size)
			if err != nil {
				return 0, err
			}
			type owned struct {
				file
				had string // what the new owner had on it
			}
			var items []owned
			for rows.Next() {
				item := owned{file: file{Owner: sql.NullString{String: oldOwner, Valid: true}, OwnerEmail: oldEmail}}
				if err := rows.Scan(&item.ID, &item.Parent, &item.Name, &item.MimeType, &item.had); err != nil {
					rows.Close()
					return 0, err
				}
				items = append(items, item)
			}
			rows.Close()
			if len(items) > 0 && folder == "" {
				if folder, err = transferFolder(ctx, tx, organizationID, oldOwner, oldEmail, newOwner, newRoot, now); err != nil {
					return 0, err
				}
			}
			var ids []string
			for _, item := range items {
				parent := item.Parent
				if parent.String == oldRoot {
					parent.String = folder
				}
				// In either My Drive, by whether the folder above it went before it, it is told in both.
				var places []string
				if top, err := topOf(ctx, tx, item.Parent.String); err != nil {
					return 0, err
				} else if top == oldRoot || top == newRoot {
					places = []string{oldRoot, newRoot}
				}
				if err := readOpenedBy(ctx, tx, &item.file); err != nil {
					return 0, err
				}
				if err := api.recordOwner(ctx, tx, person, &item.file, newOwner, item.had, places...); err != nil {
					return 0, err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE file_id = ? AND type = 'user' AND user_id = ?`, item.ID, newOwner); err != nil {
					return 0, err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE files SET owner_id = ?, parent_id = ?, unorganized = 0 WHERE id = ?`, newOwner, parent, item.ID); err != nil {
					return 0, err
				}
				if err := noteChange(ctx, tx, item.ID); err != nil {
					return 0, err
				}
				ids = append(ids, item.ID)
			}
			if err := api.classify(ctx, tx, "", newOwner, "SELECT value FROM json_each(?)", listed(ids)); err != nil {
				return 0, err
			}
			return len(items), nil
		}()
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return folder, moved, err
		}
		moved += turn
		if turn < size {
			return folder, moved, nil
		}
	}
}

// trashStays takes what someone put in the trash from folders of theirs that
// aren't in it to the top of their My Drive, before the folders are someone
// else's: whoever owns a folder opens what is in it.
func (api *API) trashStays(ctx context.Context, turns *pace, owner, root string) error {
	db := api.store.DB()
	for {
		size := turns.size()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		ids, err := idsOf(ctx, tx, `SELECT f.id FROM files f JOIN files p ON p.id = f.parent_id WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 1
			AND p.owner_id = f.owner_id AND p.trashed = 0 AND p.id <> ? LIMIT ?`, owner, root, size)
		for _, id := range ids {
			if err != nil {
				break
			}
			if _, err = tx.ExecContext(ctx, `UPDATE files SET parent_id = ? WHERE id = ?`, root, id); err == nil {
				err = noteChange(ctx, tx, id)
			}
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if len(ids) < size {
			return nil
		}
		if err := turns.next(ctx); err != nil {
			return err
		}
	}
}

// transferFolder makes the folder in the new owner's My Drive that the old
// owner's top items go into, named for them, which the old owner keeps
// editing.
func transferFolder(ctx context.Context, q querier, organizationID, oldOwner, oldEmail, newOwner, newRoot, now string) (string, error) {
	folder := NewID()
	name := oldEmail
	if name == "" {
		name = oldOwner
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO files (id, organization_id, parent_id, owner_id, last_modifying_user_id, name, name_key, mime_type, created_time, modified_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, folder, organizationID, newRoot, newOwner, newOwner, name, store.NameKey(name), FolderType, now, now); err != nil {
		return "", err
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, user_id, created_time) VALUES (?, ?, 'user', 'writer', ?, ?)`,
		NewID(), folder, oldOwner, now); err != nil {
		return "", err
	}
	return folder, noteChange(ctx, q, folder)
}
