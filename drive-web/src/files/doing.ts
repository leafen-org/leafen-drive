// The one way the screens change items: what an action makes of them shows
// in every list, the details and the folder's path at once; then the server
// is asked, item by item; what it did shows as it answered, and what it
// refused goes back as it was — the lists read again, as only the server
// knows where it stood in each.
import type { ListEdit } from "@leafen/shared-web/listPages";
import type { DriveFile } from "../api";
import { eachItem, type Each } from "./each";
import { changed, fileEdits, gone, holdPending, knownFolders, type Facts } from "./shown";

/** What an action makes of an item: its facts as they now are, or null where it leaves every list. */
export type Becomes = Facts | null;

// What is still asked of the server for what already shows as done, its window closed.
const asking = new Set<Promise<unknown>>();
/** Counts an action the server is asked for once its window has closed, till it is done and told of (backDone). */
export function inBack<T>(action: Promise<T>): Promise<T> {
  asking.add(action);
  const done = () => void asking.delete(action);
  action.then(done, done);
  return action;
}
/** Whether any is still asked for. */
export const backBusy = (): boolean => asking.size > 0;
/** Once none is: a page that goes with its window, as an editor's frame of these screens does (views/Framed.tsx), waits for it, or the asking goes with the page. */
export async function backDone(): Promise<void> {
  while (asking.size) await Promise.allSettled([...asking]);
  // What the last of them left is told first.
  await new Promise((done) => window.setTimeout(done));
}

/** One edit, then another of what it leaves. */
const then = (one: ListEdit<DriveFile>, other: ListEdit<DriveFile>): ListEdit<DriveFile> => (items, key, more) => {
  const first = one(items, key, more);
  return other(first ?? items, key, more) ?? first;
};

/** One edit of an item each: those changed, then those gone. */
export function editOf(after: { item: DriveFile; now: Becomes }[]): ListEdit<DriveFile> {
  const facts = after.flatMap(({ now }) => (now ? [now] : []));
  const away = after.flatMap(({ item, now }) => (now ? [] : [item.id]));
  return then(changed(facts, after.map(({ item }) => item)), gone(away));
}

/**
 * Does an action to items, shown first (`becomes`), asked of the server
 * (`act`), then shown as it answered (`answered`, `becomes` again where none);
 * `refused` reads the lists again where it refused one. An undo's `back` puts the items where they were in the lists
 * that can't say by themselves that they hold them (shown.ts backAsTheyAre).
 */
export async function eachShown<R>(files: DriveFile[], becomes: (file: DriveFile) => Becomes, act: (file: DriveFile) => Promise<R>,
  { answered, refused, back }: { answered?: (result: R, file: DriveFile) => Becomes; refused: () => void; back?: ListEdit<DriveFile> }): Promise<Each<DriveFile, R>> {
  const shown = editOf(files.map((item) => ({ item, now: becomes(item) })));
  const release = fileEdits.hold(back ? then(shown, back) : shown);
  const done = holdPending(files.map((item) => item.id));
  const outcome = await inBack(eachItem(files, act));
  (release(), done());
  fileEdits.show(editOf([
    ...outcome.done.map(({ item, result }) => ({ item, now: answered ? answered(result, item) : becomes(item) })),
    ...outcome.failed.map(({ item }) => ({ item, now: item as Becomes })),
  ]));
  if (outcome.failed.length) refused();
  return outcome;
}

/** An undo, or a redo: shown as an action is, then as the server answered, where it answers with the item. */
export function undoShown(items: DriveFile[], becomes: (file: DriveFile) => Becomes, act: (file: DriveFile) => Promise<unknown>,
  refused: () => void, back?: ListEdit<DriveFile>): Promise<Each<DriveFile, unknown>> {
  const answered = (answer: unknown, file: DriveFile): Becomes => {
    const now = becomes(file), said = answer as DriveFile | undefined;
    return now && said?.id === file.id ? said : now;
  };
  return eachShown(items, becomes, act, { refused, back, answered });
}

/** Items the server made (copies, shortcuts, a folder), shown in the lists they belong in without reading them again. */
export function showMade(made: DriveFile[]): void {
  if (made.length) fileEdits.show(changed(made));
}

/** A folder's name as the screens know it, else as the server says. */
export function knownName(id: string): string | undefined {
  return knownFolders.get(id)?.name;
}
