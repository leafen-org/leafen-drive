// What was made and changed without the server, and sending it once the
// server answers again: a new file is put in its folder, once (shared-web
// offlineMade.ts); one changed is sent by the office's own page, which knows
// whether someone saved another version meanwhile and keeps both then, in a
// copy. One at a time, by one
// tab; what can't go now stays for the next time. It goes as who made it
// (asPerson.ts): once someone else signs in, the rest waits here for them.
// Files are kept and read at the worker's addresses (public/sw.js).
import { forgetChangesLetGo } from "@leafen/shared-web/keptByServices";
import { madeHere } from "@leafen/shared-web/offlineKept";
import { sendMade } from "@leafen/shared-web/offlineMade";
import { readWritten, readWrittenEntry, writtenWaiting } from "@leafen/shared-web/writtenHere";
import { api, upload, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { askOffice, type Since } from "../files/officeOutOfSight";
import { readDriveAnswer, saidOf } from "../refusals";

const CHANGES = "/drive/offline/v1/changes";
const FILES = "/drive/offline/v1/files";
/** How long the office has to send one file. */
const SEND_WAIT = 3 * 60_000;

export type Change = { fileId: string; over: string; savedTime: string; facts: DriveFile; blank?: boolean };
/**
 * What became of one sent: in the drive; in My Drive, as the folder it was made for takes nothing of the person's any
 * more; in a copy, and why (`since`); left with the file's owner, no longer the person's to change nor ever theirs to
 * take, or kept here as that was refused; gone, a blank file nothing was written in; or not yet.
 */
export type Sent = { change: Change; how: "saved" | "rooted" | "copied" | "left" | "kept" | "gone" | "failed"; /** The copy's ID. */ copy?: string; since?: Since; why?: string };

/** What the worker answered, or null without one: an address it has is the server's page then. */
const fromWorker = (response: Response): Response | null => (response.headers.has("X-Leafen-Device") ? response : null);

export async function changesHere(): Promise<Change[]> {
  // What was let go of isn't sent: where that can't be told yet, nothing is.
  await forgetChangesLetGo();
  const answer = fromWorker(await fetch(CHANGES));
  return answer ? (readDriveAnswer(await answer.text()) as { changes: Change[] }).changes : [];
}

/** An editor has the file open while it holds this: it sends what it saves itself (leafen-office/office-web/src/offline.ts). */
const openIn = (id: string) => `leafen-office-${id}`;

/** Whether its editor left later words of it as it was closed, or as it still opened it (office-web leftSaves.ts, enteredCells.ts, typedAhead.ts). */
async function wordsLeft(person: string, fileId: string): Promise<boolean> {
  for (const name of ["leafen-office-unsent-saves", "leafen-office-entered-cells"] as const) if (await readWrittenEntry(name, person, fileId)) return true;
  return Object.values(await readWritten<{ fileId?: string }>("leafen-office-typed-ahead", person)).some((typed) => typed?.fileId === fileId);
}

async function sendNew(person: string, change: Change): Promise<Sent> {
  // A blank one goes from here as nothing was written in it: only where the disk says so.
  if (change.blank) await writtenWaiting(person);
  // The office's page sends it with them in it.
  if (await wordsLeft(person, change.fileId).catch(() => false)) return sendChanged(change);
  return await navigator.locks.request(openIn(change.fileId), { ifAvailable: true }, async (free): Promise<Sent> => (free ? putNew(person, change) : { change, how: "failed" }));
}

async function putNew(person: string, change: Change): Promise<Sent> {
  const held = fromWorker(await fetch(`${FILES}/${encodeURIComponent(change.fileId)}`));
  if (!held?.ok) return { change, how: "failed" };
  const letGo = () => fetch(`${CHANGES}/${encodeURIComponent(change.fileId)}`, { method: "DELETE", headers: { "X-Leafen-Owner": person, "X-Leafen-Saved": change.savedTime } });
  // Nothing was written in it, and no editor has it open: it goes, as one made in the drive does (office-web untouchedNew.ts).
  if (held.headers.has("X-Leafen-Blank")) return await letGo(), { change, how: "gone" };
  const bytes = new Uint8Array(await held.arrayBuffer());
  const file = new File([bytes], change.facts.name, { type: change.facts.mimeType });
  const arrived = await sendMade({ person, local: change.fileId, bytes, facts: change.facts },
    (parent, id) => upload(person, file, parent, () => undefined, new AbortController().signal, file.name, { id, appProperties: change.facts.appProperties }));
  // Where it is still open, its page goes on with the file it became.
  new BroadcastChannel("leafen-drive-offline").postMessage({ local: change.fileId, ...arrived });
  await letGo();
  if (arrived.over !== undefined) return { ...await sendChanged({ ...change, fileId: arrived.id }), change };
  return { change, how: arrived.rooted ? "rooted" : "saved" };
}

async function sendChanged(change: Change): Promise<Sent> {
  const said = await askOffice({ id: change.fileId, mimeType: change.facts.mimeType }, "send", SEND_WAIT);
  return { change, how: said?.how ?? "failed", copy: said?.copy, since: said?.since };
}

/** Whether one kept here is still to be told of in this tab: it is sent again and again until the drive takes it. */
function keptAnew({ fileId, savedTime }: Change): boolean {
  const told = `leafen:drive:kept-here:${fileId}:${savedTime}`;
  if (window.sessionStorage.getItem(told)) return false;
  window.sessionStorage.setItem(told, "1");
  return true;
}

/** Sends what waits here of a person, as them, telling of each as it goes and, at the end, of `all` that went or can't; answers how many still wait. */
export async function sendChanges(person: string, told: (sent: Sent) => void, all: (sent: Sent[]) => void): Promise<number> {
  const changes = await changesHere();
  if (!changes.length) return 0;
  // Only with the server there: what it answers is asked first.
  if (!(await api.about().then(() => true, () => false))) return changes.length;
  const went: Sent[] = [];
  for (const change of changes) {
    if (person !== personNow()) break;
    const sent = await (madeHere(change.fileId) ? sendNew(person, change) : sendChanged(change)).catch((error: unknown): Sent => ({ change, how: "failed", why: saidOf(error) }));
    told(sent);
    if (sent.how === "kept" ? keptAnew(change) : sent.how !== "failed" && sent.how !== "gone") went.push(sent);
  }
  if (went.length) all(went);
  return (await changesHere()).length;
}
