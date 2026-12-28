package v3

import (
	"context"
	"net/http"

	"leafen.org/leafen/internal/directory"
)

// sharingShutOut answers how many people from outside have something shared
// with them, by name or in a group, that sharing kept to the allowlisted
// domains shuts them out of (letsAcross): what the console says beside the
// list, as a domain taken off it takes from its people all they had.
func (api *API) sharingShutOut(response http.ResponseWriter, request *http.Request, _ member) {
	people, err := api.shutOutPeople(request.Context())
	if err != nil {
		writeFailure(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(sharingShutOutWire{Kind: "drive#sharingShutOut", People: people}))
}

func (api *API) shutOutPeople(ctx context.Context) (int, error) {
	// The trust rules say instead, while they are on.
	if _, on, err := api.trustRules(ctx); err != nil || on {
		return 0, err
	}
	db := api.store.DB()
	everyone, err := idsOf(ctx, db, `SELECT user_id FROM members WHERE left_time IS NULL`)
	if err != nil {
		return 0, err
	}
	guests, err := api.directory.GuestsAmong(ctx, everyone)
	if err != nil {
		return 0, err
	}
	held, people := map[whoseShare]directory.Values{}, 0
	for _, guest := range guests {
		if listed, err := api.allowlisted(ctx, guest, ""); err != nil {
			return 0, err
		} else if listed {
			continue
		}
		shares, err := api.sharesOf(ctx, db, guest)
		if err != nil {
			return 0, err
		}
		for _, whose := range shares {
			values, known := held[whose]
			if !known {
				if values, err = api.settingOf(ctx, whose); err != nil {
					return 0, err
				}
				held[whose] = values
			}
			if values.Word("externalSharingMode") == "ALLOWLISTED_DOMAINS" {
				people++
				break
			}
		}
	}
	return people, nil
}

// whoseShare is whose sharing setting holds for something shared: its shared
// drive's, or its owner's.
type whoseShare struct{ drive, owner string }

// sharesOf are whose the things are that one person was given, themselves or
// in a group.
func (api *API) sharesOf(ctx context.Context, q querier, userID string) ([]whoseShare, error) {
	groups, err := api.readGroupsOf(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT COALESCE(d.id, ''), CASE WHEN d.id IS NULL THEN COALESCE(f.owner_id, '') ELSE '' END FROM permissions p
		LEFT JOIN files f ON f.id = p.file_id LEFT JOIN drives d ON d.id = COALESCE(p.drive_id, f.drive_id)
		WHERE `+theirs+` AND p.role <> 'owner' AND COALESCE(f.trashed, 0) = 0 AND d.deleted_time IS NULL
			AND (p.expiration_time IS NULL OR p.expiration_time > ?)`, userID, groups, Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shares []whoseShare
	for rows.Next() {
		var one whoseShare
		if err := rows.Scan(&one.drive, &one.owner); err != nil {
			return nil, err
		}
		shares = append(shares, one)
	}
	return shares, rows.Err()
}

// settingOf is the sharing setting that holds for what is one's; none for
// what is another guest's, as sharing between two from outside goes by none.
func (api *API) settingOf(ctx context.Context, whose whoseShare) (directory.Values, error) {
	if whose.drive != "" {
		unit, err := driveUnit(ctx, api.store.DB(), whose.drive)
		if err != nil {
			return nil, err
		}
		return api.directory.Setting(ctx, unit, externalSharing)
	}
	if out, err := api.isOutside(ctx, whose.owner); err != nil || out || whose.owner == "" {
		return nil, err
	}
	return api.directory.SettingFor(ctx, whose.owner, externalSharing)
}
