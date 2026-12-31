package v3

import (
	"slices"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// organizationWords are what an administrator is asked of their agent's
// changes to the organization, which the agent puts to them in their
// conversation. What an installed app asks its person on a screen of
// Leafen's has its words in every language the screens speak (internal/meant).
var organizationWords = map[string]map[string]string{
	delivery.Korean: {
		"sharesImport": "가져온 파일을 전처럼 공유", "sharesMigration": "이전한 파일을 전처럼 공유", "org.changes": "조직 관리 설정 변경", "org.movesUser": "사용자를 다른 조직 단위로 이동",
		"org.deletesUnit": "조직 단위 삭제", "org.renames": "조직 이름 바꾸기", "org.sets": "드라이브 설정 변경", "org.resets": "드라이브 설정을 상위 단위의 값으로 되돌리기",
		"org.ordersGroups": "그룹 우선순위 변경", "org.setsDomains": "허용된 도메인 변경", "org.savesDirectory": "사용자 지정 디렉토리 저장", "org.deletesDirectory": "사용자 지정 디렉토리 삭제",
		"org.savesAudience": "공유 대상 그룹 저장", "org.deletesAudience": "공유 대상 그룹 삭제", "org.transfers": "한 사람의 파일 소유권을 모두 이전",
		"org.movesDrive": "공유 드라이브를 다른 조직 단위로 이동", "org.savesEditor": "외부 편집기 설정 저장", "org.setsTemplate": "기본 템플릿 지정", "org.syncsTemplate": "기본 템플릿 동기화",
		"org.deletesLabel": "라벨 삭제", "org.labelUsers": "라벨 사용 권한 변경", "org.endsLabelUse": "라벨 사용 권한 제거", "org.savesRule": "데이터 보호 규칙 저장", "org.deletesRule": "데이터 보호 규칙 삭제",
		"org.savesDetector": "감지기 저장", "org.deletesDetector": "감지기 삭제", "org.turnsTrust": "신뢰 규칙 사용 여부 변경", "org.savesTrust": "신뢰 규칙 저장",
		"org.deletesTrust": "신뢰 규칙 삭제", "org.savesRetention": "보관 규칙 저장", "org.setsRetention": "보관 규칙 설정 변경", "org.deletesRetention": "보관 규칙 삭제", "org.turnsMatter": "법적 사안 상태 변경",
		"org.deletesMatter": "법적 사안 삭제", "org.savesHold": "보존 조치 저장", "org.deletesHold": "보존 조치 삭제", "org.exports": "법적 사안의 파일 내보내기",
		"org.deletesExport": "내보낸 파일 삭제", "org.downloadsFound": "법적 사안에서 찾은 파일 다운로드", "org.deletesReport": "신고 삭제",
		"org.erasesDeleted": "영구 삭제한 파일과 지운 공유 드라이브를 지금 완전히 지우기",
		"shares.outside":    "조직 밖의 사람에게 엽니다: %[2]s (원래 %[1]s)", "shares.ours": "조직 사람에게 엽니다: %[2]s (원래 %[1]s)", "shares.many": "조직 사람 %d명에게 엽니다",
		"shares.sameAddress": "그 밖의 사람은 주소가 같은 조직 사람에게 엽니다", "shares.sameName": "그 밖의 사람은 %s에서 이름이 같은 조직 사람에게 엽니다",
		"shares.links": "링크로 열려 있던 파일은 링크가 있는 누구나 열 수 있습니다", "shares.organization": "조직 전체에 열려 있던 파일은 이 조직의 모두가 열 수 있습니다",
	},
	delivery.English: {
		"sharesImport": "Share imported files as they were", "sharesMigration": "Share migrated files as they were",
		"org.changes": "Change the organization’s settings", "org.movesUser": "Move a person to another org unit", "org.deletesUnit": "Delete an org unit",
		"org.renames": "Rename the organization", "org.sets": "Change a Drive setting", "org.resets": "Reset a Drive setting to the unit above",
		"org.ordersGroups": "Change the order of groups", "org.setsDomains": "Change the allowlisted domains",
		"org.savesDirectory": "Save a custom directory", "org.deletesDirectory": "Delete a custom directory", "org.savesAudience": "Save a target audience",
		"org.deletesAudience": "Delete a target audience", "org.transfers": "Transfer the ownership of all of a person’s files",
		"org.movesDrive": "Move a shared drive to another org unit", "org.savesEditor": "Save an outside editor’s settings",
		"org.setsTemplate": "Make a default template", "org.syncsTemplate": "Sync a default template", "org.deletesLabel": "Delete a label",
		"org.labelUsers": "Change who may use a label", "org.endsLabelUse": "Take away someone’s use of a label", "org.savesRule": "Save a data protection rule", "org.deletesRule": "Delete a data protection rule",
		"org.savesDetector": "Save a detector", "org.deletesDetector": "Delete a detector", "org.turnsTrust": "Turn the trust rules on or off",
		"org.savesTrust": "Save a trust rule", "org.deletesTrust": "Delete a trust rule", "org.savesRetention": "Save a retention rule", "org.setsRetention": "Change how retention rules apply",
		"org.deletesRetention": "Delete a retention rule", "org.turnsMatter": "Change a legal matter’s state", "org.deletesMatter": "Delete a legal matter",
		"org.savesHold": "Save a hold", "org.deletesHold": "Delete a hold", "org.exports": "Export a legal matter’s files",
		"org.deletesExport": "Delete an export", "org.downloadsFound": "Download a file found for a legal matter", "org.deletesReport": "Delete a report",
		"org.erasesDeleted": "Erase files deleted forever and deleted shared drives now",
		"shares.outside":    "Opens to someone outside the organization: %[2]s (%[1]s there)", "shares.ours": "Opens to someone of the organization: %[2]s (%[1]s there)",
		"shares.many": "Opens to %d people of the organization", "shares.sameAddress": "Anyone else’s opens to the person of the organization with the same address",
		"shares.sameName": "Anyone else’s opens to the person of the organization with the same name at %s", "shares.links": "Files a link opened there open to anyone with the link",
		"shares.organization": "Files the whole organization there could open open to everyone in this one",
	},
}

// organization is what such a change does, in the question's language. One
// known only as a change of the organization's (org.changes) has no name a
// yes for an hour could be to.
func (asking *asking) organization(word string) meant.Line {
	korean, english := organizationWords[delivery.Korean][word], organizationWords[delivery.English][word]
	if word == "org.changes" {
		return meant.Plain(organizationWords[asking.language][word])
	}
	return meant.Own(korean, english, asking.language)
}

// opening is what a change that opens an item to others is called: a change
// of the item itself, a move, and a share.
type opening struct{ opens, moves, shares meant.Line }

// opensAs names such a change by the widest it opens the item to, a
// permission's kind: what opens it to anyone with the link, or to the whole
// organization, is never called what opens it to someone is, so a yes for an
// hour to the one isn't to the other (account.AppQuestion.Hour).
func opensAs(kind string) opening {
	switch kind {
	case "anyone":
		return opening{meant.DriveOpensToAnyone, meant.DriveMovesToAnyone, meant.DriveOpensToAnyone}
	case "domain":
		return opening{meant.DriveSharesWithOrganization, meant.DriveSharesWithOrganization, meant.DriveSharesWithOrganization}
	}
	return opening{meant.DriveOpens, meant.DriveMovesOpen, meant.DriveShares}
}

// widest is the kind of the widest of some permissions.
func widest(perms []permission) string {
	for _, kind := range []string{"anyone", "domain"} {
		if slices.ContainsFunc(perms, func(perm permission) bool { return perm.kind == kind }) {
			return kind
		}
	}
	return "user"
}
