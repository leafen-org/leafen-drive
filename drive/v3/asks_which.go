package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/meant"
)

// Which of several a request is about, where it names one by an ID alone: a
// version of a file, whose use of a label, whose invitation, which of a unit's
// retention rules. "Delete an earlier version" of a file is as true of each of
// its versions, so each is said as the screen that lists it does. A request the
// drive would refuse is asked nothing about, and so says none of it.

// deletesVersion asks of a version by its number in the file's list, its name
// where it was given one, and who made it when.
func (asking *asking) deletesVersion(request *http.Request) error {
	ctx, fileID, id := request.Context(), request.PathValue("fileId"), request.PathValue("revisionId")
	return asking.triedIn(ctx, func(tx *sql.Tx) error {
		item, _, r, err := asking.api.oneVersion(ctx, tx, asking.person, fileID, id)
		if err != nil {
			return err
		}
		number := 0
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM revisions a JOIN revisions b ON a.file_id = b.file_id
			AND (a.received_time, a.rowid) <= (b.received_time, b.rowid) WHERE b.id = ?`, r.id).Scan(&number); err != nil {
			return err
		}
		if _, _, err := asking.api.droppedVersion(ctx, tx, asking.person, fileID, r.id); err != nil {
			return err
		}
		does, called := meant.DriveDeletesVersion, meant.DriveVersion(meant.Count(number))
		current := r.id == item.HeadRevision.String
		if current {
			does, called = meant.DriveDeletesCurrentVersion, meant.DriveCurrentVersion
		}
		asking.title(does, item.Name)
		made := meant.Name(r.modified)
		if at, err := time.Parse(time.RFC3339Nano, r.modified); err == nil {
			made = meant.At(at)
		}
		if who := r.madeBy(); who != "" {
			made = meant.Noted(made, meant.Name(who))
		}
		asking.more(meant.Field(called, made))
		if r.label != "" {
			asking.more(meant.Field(meant.DriveLabelVersionName, meant.Quoted(meant.Name(r.label))))
		}
		if current {
			asking.more(meant.DriveVersionBeforeStands)
		}
		asking.question.Final = true
		return nil
	})
}

// madeBy is who made a version, by their name or else their address.
func (r *revisionRow) madeBy() string {
	if r.name.String != "" {
		return r.name.String
	}
	return r.email.String
}

// makesInvitation asks of the link of a waiting share's invitation, by whom it
// is for.
func (asking *asking) makesInvitation(request *http.Request) error {
	item, address, role, _, err := asking.api.waitingShare(request.Context(), asking.person, request.PathValue("fileId"), request.PathValue("permissionId"))
	if err != nil {
		return err
	}
	asking.title(meant.DriveInvites, item.Name)
	asking.more(meant.Is(meant.Name(address), askRole(role, item)))
	return nil
}

// endsLabelUse asks of someone's use of a label taken away: whose, and what
// they could do with it.
func (asking *asking) endsLabelUse(ctx context.Context, label, id string) error {
	one, principal, role := permission{}, "", ""
	err := asking.api.store.DB().QueryRowContext(ctx, `SELECT p.type, p.principal, COALESCE(NULLIF(m.email_address, ''), p.email), COALESCE(m.display_name, ''), p.role
		FROM label_permissions p LEFT JOIN members m ON p.type = 'user' AND m.user_id = p.principal WHERE p.label_id = ? AND p.id = ?`, label, id).
		Scan(&one.kind, &principal, &one.email, &one.name, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	} else if err != nil {
		return err
	}
	who := meant.Said(meant.DriveOrganization)
	switch one.kind {
	case "user":
		one.userID = principal
		who, _, err = asking.who(ctx, one)
	case "group":
		one.groupID = principal
		who, _, err = asking.who(ctx, one)
	}
	if err != nil {
		return err
	}
	may := asking.own("이 라벨을 볼 수 있음", "Can view this label")
	if role == "APPLIER" {
		may = asking.own("라벨을 적용하고 값을 설정할 수 있음", "Can apply labels and set values")
	}
	asking.title(asking.organization("org.endsLabelUse"), asking.api.sentNamed(ctx, "labelId", label, asking.language))
	asking.more(meant.Is(who, meant.Said(may)))
	return nil
}

// downloadsFound asks of the address of a file a legal matter found, by the
// file's name beside the matter's.
func (asking *asking) downloadsFound(ctx context.Context, matter, id string) error {
	in, err := asking.api.matterOf(ctx, matter, true)
	if err != nil {
		return err
	}
	name, _, _, _, err := asking.api.foundContent(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	} else if err != nil {
		return err
	}
	asking.title(asking.organization("org.downloadsFound"), in.Name)
	asking.more(meant.Field(asking.own("파일", "File"), meant.Quoted(meant.Name(name))))
	return nil
}

// labelNamed is a label a rule's condition asks for, with the field and the
// option of it there may be.
var labelNamed = regexp.MustCompile(`label\.is\('([^'/]*)[^']*'\)`)

// deletesRetention asks of a retention rule deleted, as the console lists it:
// whose files it is for, of which label, and how long it keeps them.
func (asking *asking) deletesRetention(ctx context.Context, id string) error {
	rules, err := vaultRules(ctx, asking.api.store.DB())
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rules, func(one *vaultRule) bool { return one.ID == id })
	if at < 0 {
		return errNotFound
	}
	rule, scope := rules[at], ""
	switch rule.Scope {
	case ruleDefault:
		scope = asking.own("다른 규칙이 없는 모든 파일", "Every file no other rule is for").In(asking.language)
	case ruleOfDrives:
		scope = asking.own("모든 공유 드라이브", "All shared drives").In(asking.language)
	case ruleOfSome:
		named := make([]string, 0, len(rule.Drives))
		for _, drive := range rule.Drives {
			name := asking.api.driveName(ctx, drive)
			if name == "" {
				name = drive
			}
			named = append(named, name)
		}
		scope = strings.Join(named, ", ")
	default:
		scope = asking.api.unitPath(ctx, rule.Unit)
	}
	asking.title(asking.organization("org.deletesRetention"), scope)
	asking.question.Final, asking.question.Always = true, true
	if rule.Shared {
		asking.more(asking.own("공유 드라이브 항목도 포함합니다.", "Items from shared drives are included."))
	}
	if rule.Condition != "" {
		said := labelNamed.ReplaceAllStringFunc(rule.Condition, func(asked string) string {
			return asking.api.sentNamed(ctx, "labelId", labelNamed.FindStringSubmatch(asked)[1], asking.language)
		})
		said = strings.NewReplacer("&&", "AND", "||", "OR", "!", "NOT ").Replace(said)
		asking.more(meant.Field(asking.own("라벨", "Label"), meant.Name(said)))
	}
	asking.more(meant.Field(asking.own("보관 기간", "Retention period"), meant.Said(asking.keptFor(rule))))
	asking.more(asking.own("이 규칙으로만 보관 중인 파일은 즉시 완전히 지워질 수 있습니다.", "Files kept only by it may be permanently erased at once."))
	return nil
}

// keptFor is how long a retention rule keeps a file, from which day of its.
func (asking *asking) keptFor(rule *vaultRule) meant.Line {
	if rule.Days == 0 {
		return asking.own("무기한", "Indefinitely")
	}
	days, many := strconv.Itoa(rule.Days), "days"
	if rule.Days == 1 {
		many = "day"
	}
	switch rule.Starts {
	case startsCreated:
		return asking.own("생성일부터 "+days+"일", days+" "+many+" from the date created")
	case startsTrashed:
		return asking.own("휴지통으로 이동한 날짜부터 "+days+"일", days+" "+many+" from the date it was moved to trash")
	case startsLabel:
		return asking.own("라벨 날짜 입력란에 설정한 날짜부터 "+days+"일", days+" "+many+" from the date in its label")
	}
	return asking.own("수정된 날짜부터 "+days+"일", days+" "+many+" from the date modified")
}
