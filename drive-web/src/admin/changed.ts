// How many of a setting's fields are changed and not saved yet, each thing a
// person can turn, choose or type in its card counted by itself: a limit's
// switch, its number and its unit are three. One put back as it was is no
// change, and with none left there is nothing to save.
import { inUnits } from "@leafen/shared-web/typedNumber";
import { appsApart } from "./AppsField";
import { audiencesOf } from "./AudienceList";
import { fieldsWithin, type Field, type Values } from "./schema";

export const units = { MB: 1024 ** 2, GB: 1024 ** 3, TB: 1024 ** 4 };
export type Unit = keyof typeof units;
type Limit = Extract<Field, { kind: "limit" }>;

/** Where the unit chosen for an amount waits among its card's changes: the screen's own, never sent (sent). */
export const unitKey = (field: Limit) => `${field.amount}:unit`;

/** The unit an amount shows in: the one chosen, or the one it reads best in. */
export function unitOf(field: Limit, values: Values): Unit {
  const chosen = values[unitKey(field)], bytes = Number(values[field.amount] ?? 0);
  if (typeof chosen === "string" && chosen in units) return chosen as Unit;
  return bytes >= units.TB && bytes % units.TB === 0 ? "TB" : bytes > 0 && bytes < units.GB ? "MB" : "GB";
}

/** A setting's values as the server takes them, without what only the screen keeps. */
export const sent = (values: Values): Values => Object.fromEntries(Object.entries(values).filter(([key]) => !key.endsWith(":unit")));

/** How many of those a list holds came or went, the order of those that stayed being one change more. */
function listApart(before: string[], now: string[]): number {
  const [stayed, kept] = [before.filter((each) => now.includes(each)), now.filter((each) => before.includes(each))];
  return before.length - stayed.length + now.length - kept.length + (stayed.some((each, at) => each !== kept[at]) ? 1 : 0);
}

const words = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : []);
const labelOf = (word: string) => word.split("?")[0];

function fieldChanges(field: Field, before: Values, now: Values): number {
  const apart = (same: (value: unknown) => unknown) => Number(same(before[field.key]) !== same(now[field.key]));
  switch (field.kind) {
    case "check":
    case "onoff":
      return apart(Boolean);
    case "limit": {
      const amount = (values: Values) => Number(values[field.amount] ?? 0);
      // Off, its number and unit are shut: a number typed before it was is still kept, a unit isn't.
      if (!now[field.key]) return apart(Boolean) + Number(amount(before) !== amount(now));
      const [was, is] = [unitOf(field, before), unitOf(field, now)];
      return apart(Boolean) + Number(inUnits(amount(before), units[was]) !== inUnits(amount(now), units[is])) + Number(was !== is);
    }
    case "audiences":
      return listApart(audiencesOf(before[field.key]), audiencesOf(now[field.key]));
    case "labels": {
      // A label put on or taken off, or whose lists start with something else, is one.
      const [was, is] = [words(before[field.key]), words(now[field.key])];
      return new Set([...was.filter((word) => !is.includes(word)), ...is.filter((word) => !was.includes(word))].map(labelOf)).size;
    }
    case "apps":
      return appsApart(before, now);
    default:
      return apart((value) => String(value ?? ""));
  }
}

/** How many of a setting's fields say something else than they did. */
export const changes = (fields: Field[], before: Values, now: Values): number =>
  fieldsWithin(fields).reduce((count, field) => count + fieldChanges(field, before, now), 0);
