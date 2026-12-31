package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// What an administrator is asked before their agent saves a retention rule, in
// the words of the console's page. One that lets files go sooner than now — for
// fewer days, of fewer files, over a rule that keeps longer, or deleting what
// nobody deleted — can't be undone once they are gone, as deleting a rule can't,
// and says so with what goes; one that only keeps more is saved again as it was.

var (
	retentionScopes = map[string]bothWords{
		ruleDefault: {"다른 규칙이 없는 모든 파일", "Every file no other rule is for"}, ruleOfUnit: {"조직 단위", "Organizational unit"},
		ruleOfDrives: {"모든 공유 드라이브", "All shared drives"}, ruleOfSome: {"특정 공유 드라이브", "Specific shared drives"},
	}
	retentionForever = bothWords{"무기한", "Indefinitely"}
	retentionStarts  = map[string]bothWords{
		startsCreated: {"생성일", "Date created"}, startsModified: {"수정된 날짜", "Date modified"},
		startsTrashed: {"휴지통으로 이동한 날짜", "Date moved to trash"}, startsLabel: {"라벨 날짜 입력란에 설정한 날짜", "Date set on label date field"},
	}
	retentionEnds = map[string]bothWords{
		"true":  {"영구 삭제 여부와 관계없이 모든 항목 완전히 지우기", "Purge every item, permanently deleted or not"},
		"false": {"영구 삭제된 항목만 완전히 지우기", "Purge only permanently deleted items"},
	}
	retentionCollaborators = bothWords{"소유자와 협업자의 규칙에 따라 사용자의 드라이브 항목 보관", "Keep users’ Drive items by the rules of owners and collaborators"}
	retentionFollows       = map[bool]bothWords{
		true:  {"소유자와 협업자의 보관 규칙을 따릅니다", "Follow the owner’s and the collaborators’ retention rules"},
		false: {"소유자의 보관 규칙만 따릅니다", "Follow only the owner’s retention rules"},
	}
	// What a rule that lets files go sooner does, as its window has the
	// administrator say they understand it.
	retentionErases  = bothWords{"기간이 끝나면 삭제한 파일이 영구히 지워집니다.", "Deleted files are erased permanently once the period ends."}
	retentionDeletes = bothWords{"기간이 끝나면 사용자가 삭제하지 않은 파일도 드라이브가 삭제합니다.", "When the period ends, Drive deletes files even if people haven’t."}
	// Whether what goes can be brought back: what is erased never, what the
	// drive deletes for 25 days (expireKept).
	retentionAtOnce = bothWords{"지금 더 오래 보관 중인 삭제된 파일은 즉시 완전히 지워질 수 있고, 지워지면 되살릴 수 없습니다.",
		"Deleted files kept longer until now may be permanently erased at once, and nothing brings those back."}
	retentionRestored = bothWords{"기간이 끝나 드라이브가 삭제한 파일은 관리자가 25일 동안 복원할 수 있고, 그 뒤에는 되살릴 수 없습니다.",
		"Administrators can restore the files Drive deletes then for 25 days; after that, nothing brings them back."}
)

// retentionDays are a rule's days as they are said, 0 for without end.
func retentionDays(days int, language string) string {
	switch {
	case days == 0:
		return retentionForever.in(language)
	case language == delivery.Korean:
		return fmt.Sprintf("%d일", days)
	case days == 1:
		return "1 day"
	}
	return fmt.Sprintf("%d days", days)
}

// keepsShorter says whether a rule of so many days keeps shorter than one of
// others, 0 for without end.
func keepsShorter(days, than int) bool { return days > 0 && (than == 0 || days < than) }

// letsGoSooner says whether a rule as it would be lets go of files the rules as
// they are keep longer: was is the rule it takes the place of, nil for a new one.
func (would *vaultRule) letsGoSooner(was *vaultRule, rules []*vaultRule) bool {
	if was != nil {
		// Kept without end, it counts from no day.
		return keepsShorter(would.Days, was.Days) || would.Days > 0 && (would.Starts != was.Starts || would.LabelField != was.LabelField) ||
			would.Unit != was.Unit || was.Shared && !would.Shared || would.Condition != was.Condition ||
			slices.ContainsFunc(was.Drives, func(id string) bool { return !slices.Contains(would.Drives, id) })
	}
	// A new rule stands before the default one, and one for what is trashed before all (governing).
	return slices.ContainsFunc(rules, func(rule *vaultRule) bool {
		return (rule.Scope == ruleDefault || would.Starts == startsTrashed && rule.Starts != startsTrashed) && keepsShorter(would.Days, rule.Days)
	})
}

// savesRetention asks about a rule made, or put in place of the one by the ID.
func (asking *asking) savesRetention(ctx context.Context, sent sentBody, id string) error {
	would, language := &vaultRule{}, asking.language
	if said, err := json.Marshal(sent); err != nil || json.Unmarshal(said, would) != nil {
		return account.ErrAppUnasked
	}
	// What is wrong with it is refused as the route refuses it.
	if err := asking.api.checkRetention(ctx, would); err != nil {
		return err
	}
	rules, err := vaultRules(ctx, asking.api.store.DB())
	if err != nil {
		return err
	}
	var was *vaultRule
	if at := slices.IndexFunc(rules, func(rule *vaultRule) bool {
		return rule.ID == id || id == "" && rule.Scope == ruleDefault && would.Scope == ruleDefault
	}); at >= 0 {
		was = rules[at]
	} else if id != "" {
		return errNotFound
	}
	named := retentionScopes[would.Scope].in(language)
	if would.Unit != "" {
		named = asking.api.unitPath(ctx, would.Unit)
	}
	asking.title(asking.organization("org.savesRetention"), named)
	line := func(ko, en, value string) {
		asking.more(meant.Plain(bothWords{ko, en}.in(language) + ": " + value))
	}
	if would.Shared {
		line("공유 드라이브 항목 포함", "Include items from shared drives", onOrOff["true"].in(language))
	}
	if len(would.Drives) > 0 {
		names := make([]string, len(would.Drives))
		for at, drive := range would.Drives {
			names[at] = meant.OneLine(asking.api.driveName(ctx, drive), 120)
		}
		for _, row := range meant.Rows(retentionScopes[ruleOfSome].in(language), names, language) {
			asking.more(meant.Plain(row))
		}
	}
	if would.Condition != "" {
		line("라벨 조건", "Label condition", meant.OneLine(would.Condition, 120))
	}
	days := retentionDays(would.Days, language)
	if was != nil && was.Days != would.Days {
		days = retentionDays(was.Days, language) + " → " + days
	}
	line("파일 보관 기간", "How long to keep files", days)
	if would.Days > 0 {
		line("보관 기간 시작", "Start of retention period", retentionStarts[would.Starts].in(language))
		line("기간이 끝나면", "When the period ends", retentionEnds[strconv.FormatBool(would.ExpireAll)].in(language))
	}
	sooner := would.letsGoSooner(was, rules)
	if sooner {
		asking.more(meant.Plain(retentionErases.in(language)))
		asking.letsGo(retentionAtOnce)
	}
	if would.ExpireAll && (sooner || was == nil || !was.ExpireAll) {
		asking.more(meant.Plain(retentionDeletes.in(language)))
		asking.letsGo(retentionRestored)
	}
	return nil
}

// setsRetention asks about whether the rules of those a file is shared with keep
// it too, which only ever keep it longer: left out, a unit's rule lets go of
// what it kept of others'.
func (asking *asking) setsRetention(ctx context.Context, sent sentBody) error {
	language := asking.language
	would, said := sent.value("useCollaboratorsRules").(bool)
	if !said {
		return account.ErrAppUnasked
	}
	lets := false
	if err := asking.api.store.DB().QueryRowContext(ctx, `SELECT collaborators AND EXISTS (SELECT 1 FROM vault_rules WHERE scope = 'ORG_UNIT')
		FROM vault_state WHERE id = 1`).Scan(&lets); err != nil {
		return err
	}
	asking.title(asking.organization("org.setsRetention"), "")
	asking.more(meant.Plain(retentionCollaborators.in(language) + ": " + retentionFollows[would].in(language)))
	if lets && !would {
		asking.letsGo(retentionAtOnce)
	}
	return nil
}

// letsGo has the question be of what can't be undone, asked on every
// connection as deleting a rule is, and say what comes of a yes.
func (asking *asking) letsGo(effect bothWords) {
	asking.effects = append(asking.effects, meant.Own(effect[0], effect[1], asking.language))
	asking.question.Final, asking.question.Always = true, true
}
