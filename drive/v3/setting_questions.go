package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/meant"
)

// What an administrator is asked before their agent changes a setting: which
// it is, on whom, and what each part of it would be and is now, in the words
// of the console's page (setting_words.generated.go, written of the console's
// own list), never by the names a request has for them. A setting that comes to
// be without its words fails TestEverySettingIsAskedInWords.

// bothWords are words in Korean and in English.
type bothWords [2]string

func (words bothWords) in(language string) string {
	if language == delivery.Korean {
		return words[0]
	}
	return words[1]
}

// settingSaid is what a setting is called and its fields, in the page's order.
type settingSaid struct {
	title  bothWords
	fields []settingField
}

// settingField is what a field is called, and its values by their words (of) or
// what they are of (as): an amount in bytes, a unit, a custom directory, a
// template, target audiences, labels or apps.
type settingField struct {
	key  string
	name bothWords
	of   map[string]bothWords
	as   string
}

// onOrOff are a switch's words.
var onOrOff = map[string]bothWords{"true": {"사용", "On"}, "false": {"사용 중지", "Off"}}

// settingWord is a setting as it is said: as the console's page has it, with
// what a request can set of it and no page shows.
func settingWord(settingType string) (settingSaid, bool) {
	said, known := settingWords[settingType]
	switch settingType {
	case externalSharing:
		said.fields = append(slices.Clone(said.fields), settingField{key: "allowedPartiesForDistributingContent", name: bothWords{"{org} 외부로 콘텐츠를 옮길 수 있는 사람", "Who can move content out of {org}"}, of: map[string]bothWords{
			"ALL_ELIGIBLE_USERS": {"권한이 있는 모든 사용자", "Anyone with the access for it"}, "ELIGIBLE_INTERNAL_USERS": {"권한이 있는 조직 사용자만", "Only the organization’s users with the access for it"},
			"NONE": {"아무도 없음", "No one"}}})
	case "directory.log_addresses":
		said.fields = append(slices.Clone(said.fields), settingField{key: "enabledTime", name: bothWords{"IP 주소를 남기기 시작한 때", "IP addresses kept since"}})
	case "directory.contact_sharing":
		said.fields = append(slices.Clone(said.fields), settingField{key: "listedContacts", name: bothWords{"연락처 목록에 표시할 대상", "Who the contacts page lists"}, of: map[string]bothWords{
			"PROFILES_AND_SHARED_CONTACTS": {"조직 사용자와 공유 연락처", "The organization’s users and shared contacts"},
			"PROFILES_ONLY":                {"조직 사용자만", "The organization’s users only"}, "SHARED_CONTACTS_ONLY": {"공유 연락처만", "Shared contacts only"}}})
	case "directory.workspace_resource_type_visibility":
		said.fields = append(slices.Clone(said.fields), settingField{key: "domainSharedContacts", name: bothWords{"공유 연락처", "Shared contacts"}, of: onOrOff})
	case "directory.guests":
		return settingSaid{bothWords{"게스트", "Guests"}, []settingField{{key: "guests", name: bothWords{"게스트", "Guests"}, of: onOrOff}}}, true
	case "directory.profile_editing":
		said := settingSaid{title: bothWords{"프로필 수정", "Editing profiles"}}
		for _, one := range []struct {
			key  string
			name bothWords
		}{{"allowBirthday", bothWords{"생일", "Birthday"}}, {"allowPhones", bothWords{"전화번호", "Phone numbers"}}, {"allowPronouns", bothWords{"인칭 대명사", "Pronouns"}},
			{"allowIntroduction", bothWords{"소개", "Introduction"}}, {"allowWorkLocation", bothWords{"근무 위치", "Work location"}},
			{"allowPronunciation", bothWords{"이름 발음", "Name pronunciation"}}, {"allowGender", bothWords{"성별", "Gender"}}} {
			said.fields = append(said.fields, settingField{key: one.key, name: one.name, of: onOrOff})
		}
		return said, true
	}
	return said, known
}

// sentWords are what the organization's other settings send, by what each does
// (organizationWords) and where in the request each value is.
var sentWords = map[string]map[string]settingField{
	"org.turnsTrust": {"enabled": {name: bothWords{"신뢰 규칙", "Trust rules"}, of: onOrOff}},
	"org.movesUser": {"orgUnitPath": {name: bothWords{"조직 단위", "Organizational unit"}},
		"includeInGlobalAddressList": {name: bothWords{"디렉토리에 표시", "Shown in the directory"}, of: onOrOff}},
	"org.renames":        {"postalAddress.organizationName": {name: bothWords{"새 이름", "New name"}}},
	"org.setsDomains":    {"domains": {name: bothWords{"허용할 도메인", "Domains to allow"}}},
	"org.ordersGroups":   {"type": {name: bothWords{"설정", "Setting"}}, "groups": {name: bothWords{"그룹의 순서", "Order of the groups"}}},
	"org.savesDirectory": {"name": {name: bothWords{"이름", "Name"}}, "groupIds": {name: bothWords{"그룹", "Groups"}}},
	"org.savesAudience": {"name": {name: bothWords{"이름", "Name"}}, "description": {name: bothWords{"설명", "Description"}},
		"userKeys": {name: bothWords{"사용자", "Users"}}, "groupIds": {name: bothWords{"그룹", "Groups"}}},
}

// sentCalled is what a value a request sends is called, where it is in it where
// it has no words.
func sentCalled(word, at, language string) string {
	if field, known := sentWords[word][at]; known {
		return field.name.in(language)
	}
	return at
}

// setsPolicy asks about a setting put on a unit or a group, false where what is
// sent is no setting there are words of. What it reads of the request is what
// its route will, a name in whatever case (sentBody).
func (asking *asking) setsPolicy(ctx context.Context, sent sentBody) (bool, error) {
	object := func(value any) sentBody { read, _ := value.(map[string]any); return read }
	text := func(value any) string { read, _ := value.(string); return read }
	setting, query := object(sent.value("setting")), object(sent.value("policyQuery"))
	settingType, given := strings.TrimPrefix(text(setting.value("type")), "settings/"), object(setting.value("value"))
	said, known := settingWord(settingType)
	if !known || len(given) == 0 {
		return false, nil
	}
	was, on, err := asking.settingOn(ctx, settingType, strings.TrimPrefix(text(query.value("group")), "groups/"), strings.TrimPrefix(text(query.value("orgUnit")), "orgUnits/"))
	if err != nil {
		return false, err
	}
	organization, err := asking.api.directory.OrganizationName(ctx, asking.person.UserID)
	if err != nil {
		return false, err
	}
	changes, same := []meant.Line{}, []meant.Line{}
	rest := maps.Clone(given)
	for _, field := range said.fields {
		value, asks := given[field.key]
		if !asks {
			continue
		}
		delete(rest, field.key)
		name := asking.own(strings.ReplaceAll(field.name[0], "{org}", organization), strings.ReplaceAll(field.name[1], "{org}", organization))
		would, err := asking.settingValue(ctx, field, value)
		if err != nil {
			return false, err
		}
		is, err := asking.settingValue(ctx, field, was[field.key])
		if err != nil {
			return false, err
		}
		if changed := asking.changes(name, is, would); len(changed) > 0 {
			changes = append(changes, changed...)
		} else {
			same = append(same, asking.leaves(name, would))
		}
	}
	// What the setting doesn't have is said as it is sent: the route refuses it.
	for _, line := range sentLines(rest, func(at string) string { return at }, func(at, value string) string { return asking.api.sentNamed(ctx, at, value, asking.language) }, asking.language) {
		changes = append(changes, meant.Plain(line))
	}
	asking.title(asking.organization("org.sets"), said.title.in(asking.language))
	asking.more(on)
	switch {
	case len(changes) == 0:
		changes = same
	case len(same) > 0:
		changes = append(changes, meant.Plain(fmt.Sprintf(bothWords{"그대로 두는 설정: %d개", "Settings left as they are: %d"}.in(asking.language), len(same))))
	}
	for _, line := range changes {
		asking.more(line)
	}
	return true, nil
}

var settingNone = bothWords{"없음", "None"}

// changes says what a field is and would be, in as many lines as it takes; none
// where it stays as it is, which what it is of says and not how it reads.
func (asking *asking) changes(name meant.Line, is, would []meant.One) []meant.Line {
	return meant.ListChange(name, meant.Listed{Ones: is}, meant.Listed{Ones: would}, settingNone.in(asking.language), asking.language)
}

// leaves says a field a request names is as it is now, the first of many.
func (asking *asking) leaves(name meant.Line, value []meant.One) meant.Line {
	const most = 5
	said := meant.PlainWords(settingNone.in(asking.language))
	if called := meant.Apart(value...); len(called) > most {
		said = meant.Said(meant.AndMore(len(called)-most, meant.PlainWords(strings.Join(called[:most], ", "))))
	} else if len(called) > 0 {
		said = meant.PlainWords(strings.Join(called, ", "))
	}
	return meant.Field(name, meant.Noted(said, meant.PlainWords(bothWords{"지금과 같음", "as it is now"}.in(asking.language))))
}

// setsDomains asks about the domains files may be shared with: all that come and go.
func (asking *asking) setsDomains(ctx context.Context, sent sentBody) error {
	now, err := asking.api.directory.Domains(ctx)
	if err != nil {
		return err
	}
	wanted := []string{}
	for _, domain := range listOf(sent.value("domains")) {
		wanted = append(wanted, directory.DomainKept(domain))
	}
	// They are kept in the order of their letters, whatever order they come in.
	slices.Sort(wanted)
	field := sentWords["org.setsDomains"]["domains"].name
	name := asking.own(field[0], field[1])
	changed := asking.changes(name, meant.Texts(now), meant.Texts(wanted))
	if len(changed) == 0 {
		changed = []meant.Line{asking.leaves(name, meant.Texts(now))}
	}
	for _, line := range changed {
		asking.more(line)
	}
	return nil
}

func (asking *asking) own(ko, en string) meant.Line { return meant.Own(ko, en, asking.language) }

// settingOn is what a setting is now on a group or a unit, and a line of which
// that is: on a group it isn't set on yet, as the top unit has it.
func (asking *asking) settingOn(ctx context.Context, settingType, group, unit string) (directory.Values, meant.Line, error) {
	if group != "" {
		on := meant.Field(asking.own("그룹", "Group"), meant.Name(asking.api.groupNamed(ctx, group)))
		groups, err := asking.api.directory.GroupSettings(ctx)
		if err != nil {
			return nil, on, err
		}
		for _, one := range groups {
			if one.Group == group && one.Type == settingType {
				return one.Value, on, nil
			}
		}
		values, err := asking.api.directory.Setting(ctx, "", settingType)
		return values, on, err
	}
	values, err := asking.api.directory.Setting(ctx, unit, settingType)
	return values, meant.Field(asking.own("조직 단위", "Organizational unit"), meant.Name(asking.api.unitSaid(ctx, "id:"+strings.TrimPrefix(unit, "id:")))), err
}

// settingValue is a field's value: what it is, and what each of it is called. One
// that goes by the name of another there is — an app, an audience — is told apart
// from it, given or not.
func (asking *asking) settingValue(ctx context.Context, field settingField, value any) ([]meant.One, error) {
	if words, known := field.of[fmt.Sprint(value)]; known {
		said := words.in(asking.language)
		return []meant.One{{ID: said, Called: said}}, nil
	}
	given, all := listOf(value), []meant.One{}
	switch field.as {
	case "bytes":
		bytes := int64(0)
		switch number := value.(type) {
		case float64:
			bytes = int64(number)
		case json.Number:
			bytes, _ = number.Int64()
		}
		if bytes <= 0 {
			return nil, nil
		}
		return []meant.One{{ID: fmt.Sprint(bytes), Called: sizeSaid(bytes)}}, nil
	case "unit":
		id := strings.TrimPrefix(strings.TrimPrefix(fmt.Sprint(orEmpty(value)), "orgUnits/"), "id:")
		if id == "" {
			return []meant.One{{Called: asking.api.unitPath(ctx, "")}}, nil
		}
		return []meant.One{{ID: id, Called: asking.api.unitSaid(ctx, "id:"+id)}}, nil
	case "custom":
		customs, err := asking.api.directory.CustomDirectories(ctx)
		if err != nil {
			return nil, err
		}
		for _, one := range customs {
			all = append(all, meant.One{ID: one.ID, Called: one.Name})
		}
	case "audiences":
		audiences, err := asking.api.directory.Audiences(ctx)
		if err != nil {
			return nil, err
		}
		for _, one := range audiences {
			all = append(all, meant.One{ID: one.ID, Called: one.Name})
		}
	case "apps":
		if asking.api.installedApps == nil {
			break
		}
		apps, err := asking.api.installedApps(ctx, asking.person.UserID, true)
		if err != nil {
			return nil, err
		}
		for _, one := range apps {
			all = append(all, meant.One{ID: one.ID, Called: one.Name})
		}
	case "template", "labels":
		for _, word := range given {
			one := meant.One{ID: word}
			if field.as == "labels" {
				label, _, _ := strings.Cut(word, "?")
				one.Called = asking.api.sentNamed(ctx, "labelId", label, asking.language)
			} else if template, err := asking.api.defaultTemplate(ctx, asking.api.store.DB(), word); err == nil {
				// dropped read: names in the question's words only; unread, the template goes by its ID
				_ = asking.api.store.DB().QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, template.fileID).Scan(&one.Called)
			}
			all = append(all, one)
		}
	default:
		all = meant.Texts(given)
	}
	called, ones := map[string]string{}, make([]meant.One, 0, len(given))
	for at, name := range meant.Apart(all...) {
		called[all[at].ID] = name
	}
	for _, id := range given {
		ones = append(ones, meant.One{ID: id, Called: called[id]})
	}
	return ones, nil
}

func orEmpty(value any) any {
	if value == nil {
		return ""
	}
	return value
}

// listOf is a value as the list it is, one alone the only one in it.
func listOf(value any) []string {
	list := []string{}
	if many := reflect.ValueOf(orEmpty(value)); many.Kind() == reflect.Slice {
		for at := range many.Len() {
			list = append(list, fmt.Sprint(many.Index(at).Interface()))
		}
	} else if one := fmt.Sprint(orEmpty(value)); one != "" {
		list = append(list, one)
	}
	return list
}
