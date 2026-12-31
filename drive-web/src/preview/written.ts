// What is being written beside what is previewed — a new comment, a reply, a
// change to one —, held for each file: gone on to the next file and back, the
// preview closed and the file opened again, the page loaded again or closed,
// what was being written is there with its place, till it is sent or let go of.
// It is the person's who wrote it, kept on this device under their account as it
// is typed (shared-web/writtenHere.ts): no one else signed in here reads it, a
// sign-out asks before it goes, and it goes with it. What nobody came back to
// for a month goes too. Written with no sign-in, it goes with the page.
import { changeWrittenEntries, readWrittenAnswered } from "@leafen/shared-web/writtenHere";
import { personNow } from "../asPerson";
import type { Draft } from "./comments";

/** The words in a field so far, and whether they are given to someone as a task. */
export type Words = { text: string; given: boolean };

/** Where a field's words are held, so that the field may go and come back with them. */
export type Held = { read: () => Words | undefined; hold: (words: Words | null) => void };

/** Beside one file: the comment being written, the one open, and the words of each field by what it is for. */
type Beside = { draft: Draft | null; active: string | null; words: Map<string, Words> };

/** A field's words as this device keeps them, a new comment's with the part it is on, another's with the comment open then. */
type Kept = Words & { draft?: Draft; active?: string | null; at: number };

/** The field a new comment is written in. */
export const NEW = "new";

const NAME = "leafen-drive-words-left";
const MONTH_MS = 30 * 86_400_000;
const entryOf = (file: string, field: string) => `${file}|${field}`;

let kept: { person: string; files: Map<string, Beside> } = { person: "", files: new Map() };
// The fields whose words this page knows to be on the device, and those changed while it is being read, by each reading.
const onDevice = new Set<string>();
const readings = new Set<Set<string>>();
const files = (): Map<string, Beside> => {
  const person = personNow();
  if (kept.person !== person) (kept = { person, files: new Map() }), onDevice.clear();
  return kept.files;
};

const beside = (file: string): Beside => {
  const known = files().get(file) ?? { draft: null, active: null, words: new Map() };
  files().set(file, known);
  return known;
};

const same = (one: Words | undefined, other: Words | null) => one?.text === other?.text && one?.given === other?.given;

/** Keeps a field's words on the device as they are now, or no longer. */
function keep(file: string, field: string): void {
  const { draft, active, words } = beside(file), said = words.get(field), entry = entryOf(file, field), person = personNow();
  for (const since of readings) since.add(entry);
  if (!person) return;
  void changeWrittenEntries<Kept>(NAME, person, [entry], (entries) => {
    if (said) entries[entry] = { ...said, at: Date.now(), ...(field === NEW ? { draft: draft ?? undefined } : { active }) };
    else delete entries[entry];
  }).then((done) => void (done && said ? onDevice.add(entry) : onDevice.delete(entry)));
}

export const written = {
  beside,
  /** A file with a comment begun on it, or none, and one open. */
  leave: (file: string, draft: Draft | null, active: string | null) => {
    const its = beside(file), moved = draft !== null && its.draft?.regions !== draft.regions;
    Object.assign(its, { draft, active });
    if (moved && its.words.has(NEW)) keep(file, NEW);
  },
  /** The preview closed on a file: what has words in it alone is held, of every file gone through. */
  close: (file: string, draft: Draft | null, active: string | null) => {
    written.leave(file, draft, active);
    for (const [id, one] of files()) {
      if (!one.words.has(NEW)) one.draft = null;
      if (![...one.words.keys()].some((field) => field !== NEW)) one.active = null;
      if (!one.words.size) files().delete(id);
    }
  },
  /** What a file opened again comes back with: a comment begun on it whose words haven't gone meanwhile, and the one open. */
  opened: (file: string): Pick<Beside, "draft" | "active"> => {
    const { draft, active, words } = beside(file);
    return { draft: words.has(NEW) ? draft : null, active };
  },
  /**
   * Takes in what this device keeps of a file come to — written before the page was loaded, or in another tab, or sent
   * from there since —; whether it is other than what was here. What is written here meanwhile stands.
   */
  look: async (file: string): Promise<boolean> => {
    const person = personNow(), since = new Set<string>();
    if (!person) return false;
    readings.add(since);
    const there = await readWrittenAnswered<Kept>(NAME, person, null).finally(() => readings.delete(since));
    if (!there || personNow() !== person) return false;
    const old = Object.keys(there).filter((entry) => !(Date.now() - there[entry].at < MONTH_MS));
    if (old.length) void changeWrittenEntries(NAME, person, old, (entries) => old.forEach((entry) => delete entries[entry]));
    const its = beside(file), under = entryOf(file, "");
    let other = false, last = 0;
    for (const field of [...its.words.keys()]) {
      const entry = under + field;
      if (entry in there || since.has(entry) || !onDevice.has(entry)) continue;
      its.words.delete(field);
      other = true;
    }
    for (const [entry, { text, given, draft, active, at }] of Object.entries(there)) {
      const field = entry.slice(under.length);
      if (!entry.startsWith(under) || since.has(entry) || old.includes(entry) || (field === NEW && !draft)) continue;
      onDevice.add(entry);
      if (same(its.words.get(field), { text, given })) continue;
      its.words.set(field, { text, given });
      if (field === NEW) its.draft = draft ?? null;
      else if (at > last) (its.active = active ?? null), (last = at);
      other = true;
    }
    return other;
  },
  /** Where the words of a file's field are held. */
  heldIn: (file: string, field: string): Held => ({
    read: () => beside(file).words.get(field),
    hold: (words) => {
      const { words: all } = beside(file);
      if (same(all.get(field), words)) return;
      if (words) all.set(field, words);
      else all.delete(field);
      keep(file, field);
    },
  }),
};
