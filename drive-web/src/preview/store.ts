// The preview over the page: which item is shown, and the items the list
// behind it showed, in their order, which its arrows go through. The page and
// its address stay as they are under it; the history has an entry for it (overPage.ts).
import { useEffect, useState, useSyncExternalStore, type Dispatch, type SetStateAction } from "react";
import { FOLDER, SHORTCUT, type DriveFile } from "../api";
import { edited, fileEdits } from "../files/shown";
import { followOver, leaveOver, putOver } from "./overPage";

/** `approval` is the approval of the item it was opened at (the details pane's card), "" for none; `stepped`, it was gone on to from the one beside it. */
type Open = { id: string; among: string[]; approval: string; stepped?: boolean };

let listed: string[] = [];
/** The items the page has as it shows them, by ID: what a preview draws at once while it reads the item again. */
let had = new Map<string, DriveFile>();
let open: Open | null = null;
/** The last one shown, which Forward opens again as it was. */
let last: Open | null = null;
const listeners = new Set<() => void>();

function show(next: Open | null) {
  open = next;
  last = next ?? last;
  for (const listener of listeners) listener();
}

/** The item an item of a list previews: a shortcut's target, none for a folder. */
export function previewId(file: DriveFile): string | null {
  if (file.mimeType === SHORTCUT) {
    const target = file.shortcutDetails;
    if (target?.targetState === "DELETED" || target?.targetState === "NO_ACCESS") return null;
    return target?.targetMimeType && target.targetMimeType !== FOLDER ? target.targetId : null;
  }
  return file.mimeType === FOLDER ? null : file.id;
}

/** What the list on the page shows, in its order. */
export function setListed(files: DriveFile[]): void {
  listed = files.map(previewId).filter((id): id is string => id !== null);
  had = new Map();
  for (const file of files) keep(file);
}

/** An item as the page has it, kept where it is all of one: an item itself, read with its capabilities. */
function keep(file: DriveFile): void {
  if (previewId(file) === file.id && file.capabilities) had.set(file.id, file);
}

const hadFile = (id: string): DriveFile | null => had.get(id) ?? null;

/**
 * The item a preview shows: from its first frame as the page has it, where it has it, its content asked for then
 * beside the item read again — one round trip, not two in a row. Another item gone to with the arrows starts the same
 * way; one the page hasn't (opened at its own address, a shortcut's target) is read first. What is done to it shows
 * here as in the lists.
 */
export function useHadFile(id: string): [DriveFile | null, Dispatch<SetStateAction<DriveFile | null>>] {
  const [file, setFile] = useState<DriveFile | null>(() => hadFile(id));
  const [showing, setShowing] = useState(id);
  if (showing !== id) {
    setShowing(id);
    const now = hadFile(id);
    if (now) setFile(now);
  }
  useEffect(() => fileEdits.listen((edit) => setFile((now) => now && edited(now, edit))), []);
  return [file, setFile];
}

/** Shows an item over the page, among the items the list shows, or those given; at one of its approvals, where it is opened to see that. */
export function openPreview(file: DriveFile, given?: DriveFile[], approval = ""): void {
  const id = previewId(file);
  const among = given ? given.map(previewId).filter((one): one is string => one !== null) : listed;
  for (const one of [file, ...(given ?? [])]) keep(one);
  if (!id) return;
  putOver(id);
  show({ id, among: among.includes(id) ? among : [id], approval });
}

/** The item before (-1) or after (1) the one shown, or null at an end. */
export function besides(by: 1 | -1): string | null {
  if (!open) return null;
  // Opened again as the page was loaded again, it is among what the list shows now.
  const among = open.among.length > 1 || !listed.includes(open.id) ? open.among : listed;
  return among[among.indexOf(open.id) + by] ?? null;
}

export function stepPreview(by: 1 | -1): void {
  const next = besides(by);
  if (!open || !next) return;
  putOver(next);
  show({ ...open, id: next, approval: "", stepped: true });
}

export function closePreview(): void {
  if (!open) return;
  leaveOver();
  show(null);
}

/** Follows the browser's Back and Forward while the drive's pages are on, and the pages gone to. */
export function followPreview(): () => void {
  const stop = followOver((id) => show(id === null ? null : last?.id === id ? last : { id, among: [id], approval: "" }));
  return () => {
    stop();
    show(null);
  };
}

/** The item previewed over the page, or null. */
export function usePreviewed(): string | null {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    () => open?.id ?? null,
  );
}

/** The approval the item previewed was opened at, "" for none. */
export const previewedApproval = (): string => open?.approval ?? "";

/** Whether the item previewed was gone on to from the one beside it, not opened itself. */
export const previewStepped = (): boolean => open?.stepped === true;
