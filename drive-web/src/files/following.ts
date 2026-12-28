// The drive's lists follow what changes elsewhere — other people's changes,
// and the person's on another screen or by an agent — within seconds: the
// server says on its open socket that something of the person's changed, and
// the screens read the changes list from where they last read it, as the person
// (shared-web/src/driveChanges.ts, the way the office's screens follow it too).
// What changed shows where the lists hold it (shown.ts): changed in place, gone
// from where it no longer belongs, put where it now does; a list that only the
// server can say holds an item reads again — but a search, which stays as it was
// found —, and so do the folders' tree and the shared drives.
import { useSyncExternalStore } from "react";
import { followDriveChanges, someHolding, type DriveChange } from "@leafen/shared-web/driveChanges";
import { forgetAnswers } from "@leafen/shared-web/offlineKept";
import { api, call, FILE_FIELDS, FOLDER, type DriveFile } from "../api";
import { ApiError } from "../refusals";
import { pagesWantedOf } from "./officePages";
import { brokenOf } from "./shortcuts";
import { changed, fileEdits, gone, isPending, knownFolders, listedShortcuts } from "./shown";

type Changed = DriveChange<DriveFile>;

// A list a change may have put something in, which only the server can say, reads again on this.
let heard = 0;
const hearers = new Set<() => void>();
const heardAgain = () => {
  heard += 1;
  for (const hearer of hearers) hearer();
};

/** How many times items changed elsewhere, for a list that can't tell by itself whether it now holds one to read again on; none for one that can, or that stays as it was read (`stays`). */
export function useHeard(stays: boolean): number {
  const count = useSyncExternalStore((listener) => (hearers.add(listener), () => void hearers.delete(listener)), () => heard);
  return stays ? 0 : count;
}

// Items went out of the person's reach — deleted, their access taken away, from them or from a folder above them, which
// the changes name alone —, or what they may do with items did, by their role in a folder or a shared drive above: a list,
// and a screen showing an item (a folder open, its path, the details, a preview), reads again on this, so that it offers
// what they may do now, and one the server no longer answers for them shows nothing more of it.
let lost = 0;
const losers = new Set<() => void>();
const lostAgain = () => {
  lost += 1;
  for (const loser of losers) loser();
};

/** Whether the person may do other things in a folder now than as the screens last knew it. */
const otherwiseThere = (folder: DriveFile): boolean => {
  const was = knownFolders.get(folder.id)?.capabilities as Record<string, boolean | undefined> | undefined;
  return !!was && Object.entries(folder.capabilities ?? {}).some(([right, has]) => was[right] !== undefined && was[right] !== has);
};

/** How many times items went out of the person's reach, or what they may do with them changed by a folder above, for what shows them to read them again on. */
export function useLostHeard(): number {
  return useSyncExternalStore((listener) => (losers.add(listener), () => void losers.delete(listener)), () => lost);
}

// What the server keeps of a file beside its own facts — its approvals, its signatures, its comments, who has access —
// is in no change: a change names the file alone. Whatever shows any of it reads it again on this (ofFile.ts), one an
// action of this screen is changing too, as what was changed elsewhere meanwhile is told of once.
const news = new Map<string, number>();
const newsHearers = new Set<() => void>();
const newsOf = (ids: string[]) => {
  if (!ids.length) return;
  for (const id of ids) news.set(id, (news.get(id) ?? 0) + 1);
  for (const hearer of newsHearers) hearer();
};

/** How many times something of this file, or shared drive, was said to have changed since the page opened. */
export function useNewsOf(id: string | undefined): number {
  return useSyncExternalStore((listener) => (newsHearers.add(listener), () => void newsHearers.delete(listener)), () => (id ? (news.get(id) ?? 0) : 0));
}

// A shortcut says what became of the item it points to — in the trash, deleted, out of the person's reach, back again —,
// and a change names that item alone, not the shortcuts to it: those the lists show are read again on it. (On one taken
// from the person, the lists themselves are: useLostHeard.)
const asked = new Map<string, number>();
function shortcutsAgain(all: Changed[]): void {
  const ids = new Set(all.map((one) => one.fileId));
  // One given to the person with a folder or a shared drive above it is named by that alone.
  const given = someHolding(all);
  const waiting = listedShortcuts().filter((file) => ids.has(file.shortcutDetails?.targetId) || (given && brokenOf(file) === "NO_ACCESS"));
  const next = async (): Promise<void> => {
    const file = waiting.pop();
    if (!file) return;
    const turn = (asked.get(file.id) ?? 0) + 1;
    asked.set(file.id, turn);
    const now = await api.get(file.id).catch(() => null);
    // Answered out of turn, or being changed here, it waits for the answer to come.
    if (now && asked.get(file.id) === turn && !isPending(file.id)) fileEdits.show(changed([now]));
    return next();
  };
  for (let at = 0; at < 4; at += 1) void next();
}

/** Whether a refusal says the item isn't there for the person any more. */
export const outOfReach = (error: unknown): boolean => error instanceof ApiError && (error.status === 404 || error.status === 403);

/**
 * Follows the changes from now on while the screens are open; `aside` reads
 * again what isn't a list of items. Answers how to stop.
 */
export function followChanges(aside: () => void): () => void {
  return followDriveChanges<DriveFile>(call, FILE_FIELDS, (all) => show(all, aside), { includeLabels: "*" });
}

/** Shows what changed, what an action of this screen is doing aside: that shows as the server answers it. */
function show(all: Changed[], aside: () => void): void {
  const last = new Map<string, Changed>();
  let drives = false;
  for (const one of all) {
    if (one.changeType === "drive") {
      drives = true;
      // A shared drive deleted goes with all it held, as its top folder (of its ID) would.
      if (one.removed && one.driveId) last.set(one.driveId, { ...one, fileId: one.driveId });
    } else if (one.fileId && !isPending(one.fileId)) last.set(one.fileId, one);
  }
  const now = [...last.values()];
  const files = now.flatMap((one) => (!one.removed && one.file ? [one.file] : []));
  const away = now.flatMap((one) => (one.removed && one.fileId ? [one.fileId] : []));
  const reach = away.length > 0 || drives || files.some((file) => file.mimeType === FOLDER && otherwiseThere(file));
  if (files.length) fileEdits.show(changed(files));
  // A file whose readers now wait for its pages has them made, whether or not a list here shows it — one an action of
  // this screen is changing too, as one shared here with its readers barred from taking it.
  pagesWantedOf(all.flatMap((one) => (one.changeType === "file" && !one.removed && one.file ? [one.file] : [])));
  if (away.length) fileEdits.show(gone(away));
  void forgetAnswers(away).catch(() => undefined);
  if (files.length) heardAgain();
  if (drives || files.some((file) => file.mimeType === FOLDER) || away.length) aside();
  if (reach) lostAgain();
  shortcutsAgain(all);
  newsOf([...new Set(all.flatMap((one) => (one.changeType === "drive" ? one.driveId : one.fileId) ?? []))]);
}
