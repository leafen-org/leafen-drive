package v3

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// HeldAccount says whether a hold names a person, themselves or by their
// unit: the server doesn't delete their account while one does.
func (api *API) HeldAccount(ctx context.Context, userID string) (bool, error) {
	deciding, err := api.keeper(ctx, api.store.DB())
	if err != nil || deciding == nil {
		return false, err
	}
	return holdNames(deciding.holds, userID, func() ([]string, error) { return deciding.unitsOf(ctx, userID) })
}

// notHeld refuses taking a person's files from them, as an administrator does,
// while a hold names them, and says which matters'.
func (api *API) notHeld(ctx context.Context, userID string) error {
	deciding, err := api.keeper(ctx, api.store.DB())
	if err != nil || deciding == nil {
		return err
	}
	var matters []string
	for _, hold := range deciding.holds {
		named, err := holdNames([]vaultHold{hold}, userID, func() ([]string, error) { return deciding.unitsOf(ctx, userID) })
		if err != nil {
			return err
		}
		if named && !slices.Contains(matters, hold.matter) {
			matters = append(matters, hold.matter)
		}
	}
	if len(matters) == 0 {
		return nil
	}
	slices.Sort(matters)
	return about(forbidden("legalHold", "A legal hold keeps this person's files, so they can't be given to someone else. Matters: "+
		strings.Join(matters, ", ")+". Remove them from its holds first."), matters...)
}

// HeldAtRest is HeldAccount while the drive is off, over a connection of its
// own to the drive's file as it lies; units are those the person is in, each
// with those above it, asked for only when a hold names one.
func HeldAtRest(ctx context.Context, db querier, userID string, units func() ([]string, error)) (bool, error) {
	holds, err := vaultHolds(ctx, db, "")
	if err != nil {
		return false, err
	}
	return holdNames(holds, userID, units)
}

// HoldsInForce are the holds of the matters that aren't deleted, in a drive's
// file open here or as it lies, each with its matter's name and its own.
func HoldsInForce(ctx context.Context, db querier, hold func(of, name string)) error {
	rows, err := db.QueryContext(ctx, `SELECT m.name, h.name FROM vault_holds h JOIN vault_matters m ON m.id = h.matter_id
		WHERE m.state <> 'DELETED' ORDER BY m.name, h.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		of, name := "", ""
		if err := rows.Scan(&of, &name); err != nil {
			return err
		}
		hold(of, name)
	}
	return rows.Err()
}

// holdNames says whether one of the holds names a person, themselves or by a unit
// they are in.
func holdNames(holds []vaultHold, userID string, units func() ([]string, error)) (bool, error) {
	for _, hold := range holds {
		if slices.Contains(hold.accounts, userID) {
			return true, nil
		}
		if hold.unit == "" {
			continue
		}
		in, err := units()
		if err != nil {
			return false, err
		}
		if slices.Contains(in, hold.unit) {
			return true, nil
		}
	}
	return false, nil
}

// vaultHolds are the holds of the matters that aren't deleted, or of one of
// them alone.
func vaultHolds(ctx context.Context, q querier, matter string) ([]vaultHold, error) {
	rows, err := q.QueryContext(ctx, `SELECT h.accounts, h.unit_id, h.shared, h.created_time, m.name FROM vault_holds h JOIN vault_matters m ON m.id = h.matter_id
		WHERE m.state <> 'DELETED' AND (?1 = '' OR m.id = ?1)`, matter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holds := []vaultHold{}
	for rows.Next() {
		one, accounts := vaultHold{}, ""
		if err := rows.Scan(&accounts, &one.unit, &one.shared, &one.since, &one.matter); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(accounts), &one.accounts); err != nil {
			return nil, err
		}
		holds = append(holds, one)
	}
	return holds, rows.Err()
}
