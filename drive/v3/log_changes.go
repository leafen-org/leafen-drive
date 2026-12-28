package v3

import "strings"

// What a change the activity records, and a permission given, changed or
// taken away, are as the drive's log tells them (log.go): its events by the
// Reports API's names, with the values before and after.

// changesLogged are the log's events of an action the activity records.
func changesLogged(person member, item *file, action string, detail map[string]any) []happening {
	one := func(event string, more map[string]any) []happening {
		return []happening{happened(person, item, event, more)}
	}
	word := func(of map[string]any, key string) string {
		text, _ := of[key].(string)
		return text
	}
	switch action {
	case "create":
		if copied, _ := detail["copy"].(map[string]any); copied != nil {
			original, _ := copied["originalObject"].(map[string]any)
			return one("copy", map[string]any{"old_value": titleOf(original)})
		}
		if _, uploaded := detail["upload"]; uploaded {
			return one("upload", nil)
		}
		return one("create", nil)
	case "edit":
		return one(eventEdit, nil)
	case "rename":
		return one("rename", map[string]any{"old_value": word(detail, "oldTitle"), "new_value": word(detail, "newTitle")})
	case "move":
		return one("move", movedBetween(detail))
	case "delete":
		if word(detail, "type") == "TRASH" {
			return one("trash", nil)
		}
		return one("delete", nil)
	case "restore":
		return one("untrash", nil)
	case "appliedLabelChange":
		var events []happening
		changes, _ := detail["changes"].([]any)
		for _, each := range changes {
			change, _ := each.(map[string]any)
			types, _ := change["types"].([]string)
			for _, kind := range types {
				events = append(events, happened(person, item, strings.ToLower(kind), map[string]any{"label_title": word(change, "title"), "rule_name": word(change, "rule")}))
			}
		}
		return events
	case "permissionChange":
		// A permission's is written with the permission itself (sharingLogged).
		if limited, said := detail[limitedAccess].(bool); said && limited {
			return one("disable_inherited_permissions", nil)
		} else if said {
			return one("enable_inherited_permissions", nil)
		}
	case "leafenLock":
		if locked, _ := detail["locked"].(bool); locked {
			return one("add_lock", nil)
		}
		return one("remove_lock", nil)
	case "leafenApproval":
		return one("approval_"+strings.ToLower(word(detail, "event")), nil)
	case "comment":
		post, _ := detail["post"].(map[string]any)
		return one("comment_"+strings.ToLower(word(post, "subtype")), nil)
	}
	return nil
}

// titleOf is the title of an item a detail names (driveItemRef).
func titleOf(ref map[string]any) string {
	item, _ := ref["driveItem"].(map[string]any)
	title, _ := item["title"].(string)
	return title
}

// movedBetween names the folders a move took an item from and to.
func movedBetween(detail map[string]any) map[string]any {
	first := func(key string) string {
		refs, _ := detail[key].([]any)
		if len(refs) == 0 {
			return ""
		}
		ref, _ := refs[0].(map[string]any)
		return titleOf(ref)
	}
	return map[string]any{"old_value": first("removedParents"), "new_value": first("addedParents")}
}

// sharingLogged is a permission given, changed or taken away as the log tells
// it: whose access it is, or how wide the item is open, with the role before
// and after.
func sharingLogged(person member, item *file, added, removed *permission) happening {
	event, target, before, after := "change_user_access", "", "", ""
	for at, perm := range []*permission{removed, added} {
		if perm == nil {
			continue
		}
		switch perm.kind {
		case "anyone":
			event, target = "change_document_visibility", "anyone"
		case "domain":
			if event, target = "change_document_visibility", perm.name; target == "" {
				target = perm.domain
			}
		default:
			if target = perm.email; target == "" {
				target = perm.name
			}
		}
		if at == 0 {
			before = perm.role
		} else {
			after = perm.role
		}
	}
	return happened(person, item, event, map[string]any{"target_user": target, "old_value": before, "new_value": after})
}

// driveSettingsLogged are a shared drive's settings changed as the log tells
// them, each on its own, with what it was and is.
func driveSettingsLogged(person member, top *file, before, after *driveRow) []happening {
	state := map[bool]string{false: "unrestricted", true: "restricted"}
	var events []happening
	for _, setting := range []struct {
		name    string
		was, is bool
	}{
		{"cross_domain_sharing", before.domainOnly, after.domainOnly},
		{"direct_acl", before.membersOnly, after.membersOnly},
		{"file_organizer_can_share_folders", before.foldersOrganizer, after.foldersOrganizer},
		{"writers_can_download", before.copiers() == "managers", after.copiers() == "managers"},
		{"readers_can_download", before.copiers() != "everyone", after.copiers() != "everyone"},
	} {
		if setting.was != setting.is {
			events = append(events, happened(person, top, "shared_drive_settings_change", map[string]any{
				"shared_drive_settings_change_type": setting.name, "old_settings_state": state[setting.was], "new_settings_state": state[setting.is]}))
		}
	}
	return events
}
