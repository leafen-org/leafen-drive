import type { MessageKey } from "../../i18n";
import type { RetentionRule } from "./vaultApi";

// What the console says goes before a retention rule is saved, as an agent's
// person is told of the same (drive/v3/retention_questions.go).

/** Whether so many days are fewer than others, none (or 0) for without end. */
const fewer = (days = 0, than = 0) => days > 0 && (than === 0 || days < than);

/** From when a rule's days are counted; one without end counts none. */
const startOf = (rule: RetentionRule) => `${rule.startOfPeriod ?? "MODIFIED"} ${rule.labelDateField ?? ""}`;

/** Whether a rule as it would be lets go of files the rules as they are keep longer: `was` is the rule it takes the place of. */
function letsGoSooner(would: RetentionRule, was: RetentionRule | undefined, rules: readonly RetentionRule[]) {
  if (was) {
    return fewer(would.retentionDays, was.retentionDays) || (Boolean(would.retentionDays) && startOf(would) !== startOf(was)) ||
      (would.orgUnitId ?? "") !== (was.orgUnitId ?? "") ||
      (was.includeSharedDrives === true && !would.includeSharedDrives) || (would.labelCondition ?? "") !== (was.labelCondition ?? "") ||
      (was.sharedDriveIds ?? []).some((id) => !would.sharedDriveIds?.includes(id));
  }
  // A new rule stands before the default one, and one for what is trashed before all.
  return rules.some((rule) => (rule.scope === "DEFAULT" || (would.startOfPeriod === "TRASHED" && rule.startOfPeriod !== "TRASHED")) &&
    fewer(would.retentionDays, rule.retentionDays));
}

/** What saving the rule erases at once, and until when what it has the drive delete can be restored. */
export function whatGoes(would: RetentionRule, was: RetentionRule | undefined, rules: readonly RetentionRule[]): MessageKey[] {
  const sooner = letsGoSooner(would, was, rules);
  return [...(sooner ? ["vault.goesAtOnce" as const] : []), ...(would.purgeAll && (sooner || !was?.purgeAll) ? ["vault.goesRestorable" as const] : [])];
}
