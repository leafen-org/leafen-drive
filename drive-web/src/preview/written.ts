// What is being written beside what is previewed — a new comment, a reply, a
// change to one —, held for each file: gone on to the next file and back, or
// the preview closed and the file opened again, what was being written is
// there with its place. It is the person's who wrote it, and goes as the page
// is left.
import { personNow } from "../asPerson";
import type { Draft } from "./comments";

/** The words in a field so far, and whether they are given to someone as a task. */
export type Words = { text: string; given: boolean };

/** Where a field's words are held, so that the field may go and come back with them. */
export type Held = { read: () => Words | undefined; hold: (words: Words | null) => void };

/** Beside one file: the comment being written, the one open, and the words of each field by what it is for. */
type Beside = { draft: Draft | null; active: string | null; words: Map<string, Words> };

/** The field a new comment is written in. */
export const NEW = "new";

let kept: { person: string; files: Map<string, Beside> } = { person: "", files: new Map() };
const files = (): Map<string, Beside> => {
  const person = personNow();
  if (kept.person !== person) kept = { person, files: new Map() };
  return kept.files;
};

const beside = (file: string): Beside => {
  const known = files().get(file) ?? { draft: null, active: null, words: new Map() };
  files().set(file, known);
  return known;
};

export const written = {
  beside,
  /** Leaves a file with a comment begun on it, or none, and one open. */
  leave: (file: string, draft: Draft | null, active: string | null) => void Object.assign(beside(file), { draft, active }),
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
  /** Where the words of a file's field are held. */
  heldIn: (file: string, field: string): Held => ({
    read: () => beside(file).words.get(field),
    hold: (words) => void (words ? beside(file).words.set(field, words) : beside(file).words.delete(field)),
  }),
};
