// What the drive's lists show beside what the server last said: each list
// kept by its key, so one gone back to shows at once; what is done to items
// shown in every list before the server answers, and laid on what is read
// until it has; and how each list orders and what it holds, so an item
// changed goes where it now belongs (shared-web/src/listKept.ts).
import { backAsListed, gone, keptLists, listEdits, placed, type ListEdit } from "@leafen/shared-web/listPages";
import { compareNames } from "@leafen/shared-web/nameOrder";
import { FOLDER, SHORTCUT, type DriveFile } from "../api";
import { language } from "../i18n";
import { likeFolder } from "./shortcuts";

export const keptFiles = keptLists<DriveFile>();
export const fileEdits = listEdits<DriveFile>(keptFiles);

/** What a list holds — true, false, or undefined where only the server says — and in what order. */
export type ListRule = { belongs?: (file: DriveFile) => boolean | undefined; compare?: (one: DriveFile, other: DriveFile) => number };
const rules = new Map<string, ListRule>();

/** Says what the list of a key holds and in what order; its screen says it as it shows it. */
export function ruleFor(key: string, rule: ListRule): void {
  rules.set(key, rule);
}

/** Items an action of the screens is changing, which the server's word on them waits for (doing.ts). */
const pending = new Map<string, number>();
export const isPending = (id: string): boolean => pending.has(id);
export function holdPending(ids: string[]): () => void {
  for (const id of ids) pending.set(id, (pending.get(id) ?? 0) + 1);
  return () => {
    for (const id of ids) {
      const left = (pending.get(id) ?? 1) - 1;
      if (left > 0) pending.set(id, left);
      else pending.delete(id);
    }
  };
}

/** An item as an edit gives it: some of its facts, or all of them. */
export type Facts = Partial<DriveFile> & { id: string };
const whole = (facts: Facts): facts is DriveFile => typeof facts.name === "string" && typeof facts.mimeType === "string";
/**
 * An item with what is now known of it. The server's answer, which comes with its capabilities, is all there is to it:
 * what it leaves out — a lock, labels, the drive or the trash it was in — is no more; only who made it, which is ever
 * the same, is told where one item alone is asked for. An action's facts are laid on the rest.
 */
const withFacts = (item: DriveFile | undefined, facts: Facts): Facts =>
  facts.capabilities && whole(facts) ? { leafenCreator: item?.leafenCreator, ...facts } : { ...item, ...facts };

/**
 * Items as they now are, in every list: changed where they are, out of a list
 * they no longer belong in, put in one they now do — where its order puts
 * them, unless that is past the pages read —, and moved where their order
 * changed. `of` are the items the facts are of: a list one is put in, which
 * doesn't show it, has the rest of its facts from there.
 */
export function changed(facts: Facts[], of: DriveFile[] = []): ListEdit<DriveFile> {
  const rest = new Map(of.map((item) => [item.id, item]));
  const wholes = facts.map((one) => withFacts(rest.get(one.id), one)).filter(whole);
  const byId = new Map(facts.map((one) => [one.id, one]));
  return (items, key, more) => {
    const { belongs, compare } = rules.get(key) ?? {};
    let touched = false;
    let out: DriveFile[] = [];
    const moved: DriveFile[] = [];
    for (const [index, item] of items.entries()) {
      const now = byId.get(item.id);
      if (!now) {
        out.push(item);
        continue;
      }
      touched = true;
      const merged = withFacts(item, now) as DriveFile;
      if (belongs?.(merged) === false) continue;
      const before = items[index - 1], after = items[index + 1];
      if (compare && ((before && compare(before, merged) > 0) || (after && compare(merged, after) > 0))) moved.push(merged);
      else out.push(merged);
    }
    for (const item of moved) out = placed(out, item, compare);
    for (const one of wholes) {
      if (items.some((item) => item.id === one.id) || belongs?.(one) !== true) continue;
      const last = out[out.length - 1];
      if (more && (!compare || (last && compare(one, last) > 0))) continue;
      out = placed(out, one, compare);
      touched = true;
    }
    return touched ? out : undefined;
  };
}

export { gone };

/**
 * Items back where they stand now, once an action that takes them out of the lists is undone (backAsListed): an edit
 * made before it. A list that can say what it holds has them back by `changed`; the others — a search, Recent — so.
 */
export const backAsTheyAre = (items: DriveFile[]): ListEdit<DriveFile> =>
  backAsListed(items, keptFiles.each, (key, item) => rules.get(key)?.belongs?.(item) === false);

/** The items of these IDs as a list last showed them, those no list shows left out. */
export function listedItems(ids: string[]): Map<string, DriveFile> {
  const wanted = new Set(ids);
  const found = new Map<string, DriveFile>();
  keptFiles.each((_key, { items }) => items.forEach((item) => wanted.has(item.id) && found.set(item.id, item)));
  return found;
}

/** The shortcuts the lists show. */
export function listedShortcuts(): DriveFile[] {
  const found = new Map<string, DriveFile>();
  keptFiles.each((_key, { items }) => items.forEach((item) => item.mimeType === SHORTCUT && found.set(item.id, item)));
  return [...found.values()];
}

/** The names of what the lists show in a folder. */
export function namesListedIn(folder: string): Set<string> {
  const names = new Set<string>();
  keptFiles.each((_key, { items }) => items.forEach((item) => item.parents?.[0] === folder && !item.trashed && names.add(item.name)));
  return names;
}

/** Folders the screens know of, by their IDs: a folder's path draws from them before the server says it. */
export const knownFolders = new Map<string, DriveFile>();

/** Keeps the folders among items. */
export function knowFolders(items: DriveFile[]): void {
  for (const item of items) if (item.mimeType === FOLDER) knownFolders.set(item.id, item);
}

fileEdits.listen((edit) => {
  const before = [...knownFolders.values()];
  const folders = edit(before, "", false);
  if (!folders) return;
  // One gone from every list is known no more: its name never draws a path again.
  const left = new Set(folders.map((folder) => folder.id));
  for (const folder of before) if (!left.has(folder.id)) knownFolders.delete(folder.id);
  for (const folder of folders) knownFolders.set(folder.id, folder);
});

/** The facts of an item as an edit leaves them, for what shows one item (the details, a preview). */
export function edited(file: DriveFile, edit: ListEdit<DriveFile>): DriveFile {
  return edit([file], "", false)?.[0] ?? file;
}

/** Compares two names as the server sorts them, for the person's language. */
export const byName = (one: string, other: string): number => compareNames(language(), one, other);

const folderFirst = (file: DriveFile) => (likeFolder(file) ? 0 : 1);
type Key = (file: DriveFile) => string | undefined;
const times: Record<string, Key> = {
  modifiedTime: (file) => file.modifiedTime, modifiedByMeTime: (file) => file.modifiedByMeTime, viewedByMeTime: (file) => file.viewedByMeTime,
  sharedWithMeTime: (file) => file.sharedWithMeTime, trashedTime: (file) => file.trashedTime, createdTime: (file) => file.createdTime,
};

/**
 * The order a list's orderBy asks for, as the server gives it: undefined for
 * one the screens can't tell (a search's, by how well each matches). Items
 * alike in it go by their IDs, the way its first key goes.
 */
export function orderOf(orderBy: string): ListRule["compare"] {
  if (!orderBy) return undefined;
  const terms = orderBy.split(",").map((part) => part.trim().split(/\s+/u));
  const steps: ((one: DriveFile, other: DriveFile) => number)[] = [];
  let down: boolean | undefined;
  for (const [key, way] of terms) {
    const descending = way === "desc";
    if (key === "folder") {
      steps.push((one, other) => folderFirst(one) - folderFirst(other));
      continue;
    }
    down ??= descending;
    const sign = descending ? -1 : 1;
    if (key === "name") {
      steps.push((one, other) => sign * byName(one.name, other.name));
      continue;
    }
    if (key === "quotaBytesUsed") {
      steps.push((one, other) => sign * (Number(one.quotaBytesUsed ?? 0) - Number(other.quotaBytesUsed ?? 0)));
      continue;
    }
    const time = times[key];
    if (!time) return undefined;
    // An item with no value comes before every other, the way the order goes up.
    steps.push((one, other) => {
      const [a, b] = [time(one), time(other)];
      return sign * (a === b ? 0 : a === undefined ? -1 : b === undefined ? 1 : a < b ? -1 : 1);
    });
  }
  return (one, other) => {
    for (const step of steps) {
      const by = step(one, other);
      if (by) return by;
    }
    return (down ? -1 : 1) * (one.id < other.id ? -1 : one.id > other.id ? 1 : 0);
  };
}
