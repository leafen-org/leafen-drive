package v3

import (
	"cmp"
	"context"
	"slices"

	"leafen.org/leafen/internal/directory"
)

// The drive's settings in the admin console, which the family's directory
// keeps on each organizational unit and company group (internal/directory):
// a unit's people, and the shared drives it holds, go by them, and a group's
// people by the group's first. The directory answers what a person, or a
// shared drive's unit, goes by.

// Settings types.
const (
	externalSharing      = "drive_and_docs.external_sharing"
	generalAccessDefault = "drive_and_docs.general_access_default"
	sharedDriveCreation  = "drive_and_docs.shared_drive_creation"
	driveSDK             = "drive_and_docs.drive_sdk"
	appAccess            = "drive_and_docs.app_access"
	serviceStatus        = "drive_and_docs.service_status"
	approvalsSetting     = "drive_and_docs.approvals"
	signaturesSetting    = "drive_and_docs.esignature"
	sharedDriveMoves     = "drive_and_docs.shared_drive_moves"
	userStorageLimit     = "drive_and_docs.user_storage_limit"
	driveStorageLimit    = "drive_and_docs.shared_drive_storage_limit"
	targetAudiences      = "drive_and_docs.target_audiences"
	templatesSetting     = "drive_and_docs.templates"
	defaultTemplates     = "drive_and_docs.default_templates"
	userTakeout          = "drive_and_docs.user_takeout"
)

// Settings are the drive's settings, each with what holds until an
// administrator sets it.
func Settings(shared *directory.Directory) []directory.Setting {
	return append([]directory.Setting{
		{Type: externalSharing, Defaults: directory.Values{
			"externalSharingMode":                          "ALLOWED",
			"allowReceivingExternalFiles":                  true,
			"warnForExternalSharing":                       true,
			"allowNonGoogleInvites":                        true,
			"allowPublishingFiles":                         true,
			"accessCheckerSuggestions":                     "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC",
			"allowedPartiesForDistributingContent":         "ALL_ELIGIBLE_USERS",
			"allowReceivingFilesOutsideAllowlistedDomains": true,
			"allowNonGoogleInvitesInAllowlistedDomains":    false,
			"warnForSharingOutsideAllowlistedDomains":      true,
		}, Words: map[string][]string{
			"externalSharingMode":                  {"ALLOWED", "ALLOWLISTED_DOMAINS", "DISALLOWED"},
			"accessCheckerSuggestions":             {"RECIPIENTS_ONLY", "RECIPIENTS_OR_AUDIENCE", "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC"},
			"allowedPartiesForDistributingContent": {"ALL_ELIGIBLE_USERS", "ELIGIBLE_INTERNAL_USERS", "NONE"},
		}},
		{Type: generalAccessDefault, Defaults: directory.Values{"defaultFileAccess": "PRIVATE_TO_OWNER"},
			Words: map[string][]string{"defaultFileAccess": {"PRIVATE_TO_OWNER", "PRIMARY_AUDIENCE_WITH_LINK", "PRIMARY_AUDIENCE_WITH_LINK_OR_SEARCH"}}},
		{Type: sharedDriveCreation, Defaults: directory.Values{
			"allowSharedDriveCreation":           true,
			"orgUnitForNewSharedDrives":          "CUSTOM_ORG_UNIT",
			"customOrgUnit":                      "",
			"allowManagersToOverrideSettings":    true,
			"allowExternalUserAccess":            true,
			"allowNonMemberAccess":               true,
			"allowedPartiesForDownloadPrintCopy": "ALL",
			"allowContentManagersToShareFolders": true,
		}, Words: map[string][]string{
			"orgUnitForNewSharedDrives":          {"CREATOR_ORG_UNIT", "CUSTOM_ORG_UNIT"},
			"allowedPartiesForDownloadPrintCopy": {"ALL", "EDITORS_ONLY", "MANAGERS_ONLY"},
		}},
		{Type: driveSDK, Defaults: directory.Values{"enableDriveSdkApiAccess": true}},
		// Which installed apps reach the drive as their people (installed_apps.go),
		// as Google's API controls have it for Drive: an app trusted, limited or
		// blocked, and Drive open to limited apps or to trusted ones alone.
		{Type: appAccess, Defaults: directory.Values{"driveAccess": "UNRESTRICTED", "trustedApps": []string{}, "blockedApps": []string{}},
			Words: map[string][]string{"driveAccess": {"UNRESTRICTED", "RESTRICTED"}}},
		directory.Status(serviceStatus),
		{Type: approvalsSetting, Defaults: directory.Values{"allowApprovalsOnOwnedFiles": true, "allowRequestingApprovalsOnOtherFiles": true}},
		{Type: signaturesSetting, Defaults: directory.Values{"allowRequestingSignatures": true}},
		shared.AudienceList(targetAudiences),
		{Type: sharedDriveMoves, Defaults: directory.Values{"allowEditorsToMoveFiles": false}},
		{Type: userStorageLimit, Defaults: directory.Values{"limitEnabled": false, "limitBytes": float64(0)}},
		{Type: driveStorageLimit, Defaults: directory.Values{"limitEnabled": false, "limitBytes": float64(0)}},
		{Type: templatesSetting, Defaults: directory.Values{"enableCustomTemplates": true, "submission": "OPEN"},
			Words: map[string][]string{"submission": {"OPEN", "MODERATED", "RESTRICTED"}}},
		// The default template of each kind of file, by its ID (default_templates.go).
		{Type: defaultTemplates, Defaults: directory.Values{"presentation": ""}},
		// Whether people take all they keep in My Drive out at once (takeout.go).
		{Type: userTakeout, Defaults: directory.Values{"takeoutStatus": "ENABLED"}, Words: map[string][]string{"takeoutStatus": {"ENABLED", "DISABLED"}}},
	}, personSettings()...)
}

// sharingSettings are the organization's sharing settings that hold for
// sharing an item, each of which must let it: what its shared drive's unit
// goes by; or, for an item in My Drive, what its owner goes by, past which no
// one shares it, and, where that is someone else — an editor from another unit
// or from outside —, what they go by themselves.
func (api *API) sharingSettings(ctx context.Context, q querier, person member, item *file) ([]directory.Values, error) {
	if item.Drive.Valid {
		unit, err := driveUnit(ctx, q, item.Drive.String)
		if err != nil {
			return nil, err
		}
		values, err := api.directory.Setting(ctx, unit, externalSharing)
		return []directory.Values{values}, err
	}
	whose := []string{person.UserID}
	if owner := item.Owner.String; owner != "" && owner != person.UserID {
		whose = []string{owner, person.UserID}
	}
	held := []directory.Values{}
	for _, each := range whose {
		values, err := api.directory.SettingFor(ctx, each, externalSharing)
		if err != nil {
			return nil, err
		}
		held = append(held, values)
	}
	return held, nil
}

// driveUnit is the unit a shared drive is in, as the drive keeps it: "" for
// one never put in any, which the directory reads as the top one.
func driveUnit(ctx context.Context, q querier, driveID string) (string, error) {
	var unit string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(org_unit_id, '') FROM drives WHERE id = ?`, driveID).Scan(&unit)
	return unit, err
}

// sharingAllows says whether the organization's sharing settings let the
// person give this access to the item: outside the organization — someone
// with no account here, a guest, or anyone with the link — only as far as each
// of the settings that hold for the item goes (sharingSettings). Where one
// warns of it and the request asked to be told (permissionInput.warn), it is
// refused as a warning, for the person to share all the same. The organization
// and its target audiences are given what is theirs to give: one that is
// offered for the item (audiencesFor). A guest, no part of the organization, is
// offered none, and invites no one who has no account here.
func (api *API) sharingAllows(ctx context.Context, q querier, person member, item *file, wanted permissionInput, to recipient) error {
	if wanted.Type == "domain" {
		if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
			if err == nil {
				err = forbidden("sharingNotSupported", "Only the organization's people can open an item to it.")
			}
			return err
		}
		if wanted.gallery {
			return nil
		}
		offered, err := api.audiencesFor(ctx, q, person, item)
		if err != nil || slices.ContainsFunc(offered, func(audience directory.TargetAudience) bool {
			return audience.Domain(person.organizationID) == to.organization
		}) {
			return err
		}
		return forbidden("sharingNotSupported", "The organization doesn't offer this target audience for this item.")
	}
	if to.address != "" {
		if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
			return cmp.Or(err, invitesNone(to))
		}
	}
	rules, trusting, err := api.trustRules(ctx)
	if err != nil {
		return err
	}
	if trusting && (to.userID != "" || to.address != "") {
		return api.trustAllowsShare(ctx, q, person, item, wanted, to, rules)
	}
	if wanted.Type != "anyone" && !to.outside {
		return nil
	}
	held, err := api.sharingSettings(ctx, q, person, item)
	if err != nil {
		return err
	}
	if wanted.Type == "anyone" {
		if published, err := api.publishes(ctx, q, item, held); err != nil || published {
			return err
		}
		return forbidden("publishOutNotPermitted", "This item can't be shared with anyone who has the link.")
	}
	warned := false
	for _, values := range held {
		warns, err := api.givesOut(ctx, values, to)
		if err != nil {
			return err
		}
		warned = warned || warns
	}
	if wanted.warn && warned {
		return about(forbidden("shareOutWarning", to.shown+" is outside the organization, which asks for care in sharing outside it."), to.shown)
	}
	return nil
}

// givesOut refuses what sharing settings don't let be shared with someone
// outside the organization, and says whether they warn of it where they do.
func (api *API) givesOut(ctx context.Context, values directory.Values, to recipient) (warns bool, err error) {
	reaches, err := api.letsAcross(ctx, values, to.userID, to.shown, false)
	if err != nil {
		return false, err
	}
	// Whether those with no account here may be invited is asked only of them.
	listed := values.Word("externalSharingMode") == "ALLOWLISTED_DOMAINS"
	invites, warning := "allowNonGoogleInvites", "warnForExternalSharing"
	if listed {
		invites, warning = "allowNonGoogleInvitesInAllowlistedDomains", "warnForSharingOutsideAllowlistedDomains"
	}
	switch {
	case !reaches && listed:
		return false, about(forbidden("shareOutNotPermitted", "This item can be shared outside the organization only with allowlisted domains."), to.shown)
	case !reaches:
		return false, about(forbidden("shareOutNotPermitted", "This item can't be shared outside the organization."), to.shown)
	case to.userID == "" && !values.Flag(invites):
		return false, invitesNone(to)
	}
	return values.Flag(warning), nil
}

// invitesNone refuses a share with an address no account here has.
func invitesNone(to recipient) error {
	return about(forbidden("shareOutNotPermitted", "Only people with an account on this server can be invited."), to.shown)
}

// audiencesFor are the target audiences an item may be opened to, the first
// the one taken for its own: those its shared drive's unit is offered, or,
// in My Drive, the person sharing it.
func (api *API) audiencesFor(ctx context.Context, q querier, person member, item *file) ([]directory.TargetAudience, error) {
	if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
		return nil, err
	}
	if !item.Drive.Valid {
		return api.directory.AudiencesFor(ctx, person.UserID, targetAudiences)
	}
	unit, err := driveUnit(ctx, q, item.Drive.String)
	if err != nil {
		return nil, err
	}
	return api.directory.AudiencesOn(ctx, unit, targetAudiences)
}

// mayPublish says whether sharing settings let files be opened to anyone
// with the link.
func mayPublish(values directory.Values) bool {
	return values.Word("externalSharingMode") == "ALLOWED" && values.Flag("allowPublishingFiles")
}

// scopesOf are the general accesses an item may be given: not what its shared
// drive, or the organization's settings, would refuse (driveAllows,
// sharingAllows), with the target audiences domain is to choose from, and
// which of them the access checker offers as someone is named who can't open
// the item, beside giving it to them alone.
type scopes struct {
	allowed, checked []string
	audiences        []targetAudienceWire
}

func (api *API) scopesOf(ctx context.Context, q querier, person member, item *file) (scopes, error) {
	may := scopes{allowed: []string{"restricted"}, checked: []string{}, audiences: []targetAudienceWire{}}
	if item.Rules.has(ruleMembersOnly) {
		return may, nil
	}
	offered, err := api.audiencesFor(ctx, q, person, item)
	if err != nil {
		return may, err
	}
	if may.audiences, err = api.audiencesShown(ctx, offered); err != nil {
		return may, err
	}
	held, err := api.sharingSettings(ctx, q, person, item)
	if err != nil {
		return may, err
	}
	// What the access checker offers is the least any of them has it offer.
	offers := func(words ...string) bool {
		return !slices.ContainsFunc(held, func(values directory.Values) bool {
			return !slices.Contains(words, values.Word("accessCheckerSuggestions"))
		})
	}
	if len(offered) > 0 {
		may.allowed = append(may.allowed, "domain")
		if offers("RECIPIENTS_OR_AUDIENCE", "RECIPIENTS_OR_AUDIENCE_OR_PUBLIC") {
			may.checked = append(may.checked, "domain")
		}
	}
	published, err := api.publishes(ctx, q, item, held)
	if err != nil {
		return may, err
	}
	if published && !item.Rules.has(ruleDomainOnly) {
		may.allowed = append(may.allowed, "anyone")
		if offers("RECIPIENTS_OR_AUDIENCE_OR_PUBLIC") {
			may.checked = append(may.checked, "anyone")
		}
	}
	return may, nil
}

// mayCreateDrives says whether the organization lets the person make shared drives.
// A shared drive is the organization's: a guest makes none.
func (api *API) mayCreateDrives(ctx context.Context, userID string) (bool, error) {
	if outside, err := api.isOutside(ctx, userID); err != nil || outside {
		return false, err
	}
	values, err := api.directory.SettingFor(ctx, userID, sharedDriveCreation)
	if err != nil {
		return false, err
	}
	return values.Flag("allowSharedDriveCreation"), nil
}

// unitForDrive is the unit a shared drive someone makes goes in: the one the
// setting names — the top one for none, or for one that isn't there — or
// theirs.
func (api *API) unitForDrive(ctx context.Context, userID string, made directory.Values) (string, error) {
	if made.Word("orgUnitForNewSharedDrives") == "CUSTOM_ORG_UNIT" {
		return made.Word("customOrgUnit"), nil
	}
	return api.directory.UnitOf(ctx, userID)
}

// domainSharingPolicy is the person's sharing outside the organization in
// about's words: allowed, allowedWithWarning, incomingOnly or disallowed.
// While the trust rules are on it is what they say of their sharing with
// anyone at all.
func (api *API) domainSharingPolicy(ctx context.Context, userID string) (string, error) {
	rules, on, err := api.trustRules(ctx)
	if err != nil {
		return "", err
	}
	if on {
		whose, err := api.side(ctx, userID, "")
		if err != nil {
			return "", err
		}
		action, _, err := api.trusts(ctx, rules, whose, trusted{outside: true})
		return map[string]string{trustAllows: "allowed", trustWarns: "allowedWithWarning", trustBlocks: "disallowed"}[action], err
	}
	values, err := api.directory.SettingFor(ctx, userID, externalSharing)
	if err != nil {
		return "", err
	}
	switch {
	case values.Word("externalSharingMode") == "DISALLOWED" && values.Flag("allowReceivingExternalFiles"):
		return "incomingOnly", nil
	case values.Word("externalSharingMode") == "DISALLOWED":
		return "disallowed", nil
	case values.Flag("warnForExternalSharing"):
		return "allowedWithWarning", nil
	}
	return "allowed", nil
}

// applyGeneralAccessDefault gives a new item in My Drive the general access
// the maker's unit gives new items: none, or the first target audience they
// are offered, with the link (and finding it by search). A guest is offered
// none.
func (api *API) applyGeneralAccessDefault(ctx context.Context, q querier, person member, id string) error {
	values, err := api.directory.SettingFor(ctx, person.UserID, generalAccessDefault)
	if err != nil {
		return err
	}
	discovery := 0
	switch values.Word("defaultFileAccess") {
	case "PRIMARY_AUDIENCE_WITH_LINK":
	case "PRIMARY_AUDIENCE_WITH_LINK_OR_SEARCH":
		discovery = 1
	default:
		return nil
	}
	offered, err := api.directory.AudiencesFor(ctx, person.UserID, targetAudiences)
	if err != nil || len(offered) == 0 {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, domain, allow_file_discovery, created_time)
		VALUES (?, ?, 'domain', 'reader', ?, ?, ?)`, NewID(), id, offered[0].Domain(person.organizationID), discovery, Now())
	return err
}

// approvalsAllowed says whether the organization lets the person ask for
// approvals on an item: one of the organization's own, a shared drive's
// among them, or one of somebody's outside it, each a setting of its own.
func (api *API) approvalsAllowed(ctx context.Context, userID string, item *file) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, approvalsSetting)
	if err != nil {
		return false, err
	}
	outside, err := api.isOutside(ctx, item.Owner.String)
	if err != nil {
		return false, err
	}
	if outside {
		return values.Flag("allowRequestingApprovalsOnOtherFiles"), nil
	}
	return values.Flag("allowApprovalsOnOwnedFiles"), nil
}

// signaturesAllowed says whether the organization lets the person ask for
// electronic signatures; one who is asked to sign always may.
func (api *API) signaturesAllowed(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, signaturesSetting)
	if err != nil {
		return false, err
	}
	return values.Flag("allowRequestingSignatures"), nil
}

// takeoutAllowed says whether the organization lets the person export all they
// keep in My Drive at once.
func (api *API) takeoutAllowed(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, userTakeout)
	if err != nil {
		return false, err
	}
	return values.Word("takeoutStatus") != "DISABLED", nil
}

// serviceAllows says whether the person has the drive on, and, for a
// request an agent or app makes with a key, whether it lets apps reach the
// drive through the API (Google's Drive SDK setting).
func (api *API) serviceAllows(ctx context.Context, userID string, key bool) error {
	status, err := api.directory.SettingFor(ctx, userID, serviceStatus)
	if err != nil {
		return err
	}
	if !status.On() {
		return forbidden("domainPolicy", "Leafen Drive is turned off for this user.")
	}
	if key {
		sdk, err := api.directory.SettingFor(ctx, userID, driveSDK)
		if err != nil {
			return err
		}
		if !sdk.Flag("enableDriveSdkApiAccess") {
			return forbidden("domainPolicy", "The domain administrators have disabled Drive apps.")
		}
	}
	return nil
}

// editorsMoveIntoSharedDrives says whether the person's setting lets editors move
// files they edit from My Drive into shared drives.
func (api *API) editorsMoveIntoSharedDrives(ctx context.Context, userID string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, userID, sharedDriveMoves)
	if err != nil {
		return false, err
	}
	return values.Flag("allowEditorsToMoveFiles"), nil
}
