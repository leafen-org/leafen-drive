// The pictures of files that came without one — by a program, a synced folder
// or a phone — and that no one has opened yet. A film's, a text's and a
// picture's of a kind the server doesn't read this page draws (pictureDrawing.ts); an office file's the office does, in a frame out
// of sight (/office/<kind>/d/<file>/picture). Files seen without one are drawn
// first, then a few of the office's just uploaded; the rest when someone looks
// at their folder. One at a time, once the uploads are done and the hands
// rest, and never on a phone or where data is saved.
import { useEffect, useRef, useSyncExternalStore, type RefObject } from "react";
import { api, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import { editorKind, editorKnown, editorsAvailable } from "./editors";
import { decodesHeic, isHeic } from "./heic";
import { askOffice } from "./officeOutOfSight";
import { firstScene, give, isFilm, isPicture, isText, ofText, pictureFrom, TEXT_DRAWN } from "./pictureDrawing";
import { uploadsLeft } from "./uploads";

/** Larger files aren't drawn by the office, nor a picture. A film or a text is read no further than its picture needs. */
const DRAWN_MOST = 64 << 20;
/** Of the files uploaded together, how many are drawn unseen. */
const UNSEEN_MOST = 20;
const DRAW_WAIT = 40_000;
/** How long the keyboard and the pointer rest before one is drawn. */
const REST = 1500;

const seen = new Map<string, DriveFile>();
let uploaded: DriveFile[] = [];
/** Drawn, or tried, while this page is open: a version that couldn't be drawn isn't tried again. */
const tried = new Set<string>();
/** The addresses of the pictures drawn while this page is open, by the versions they are of: the lists read before go on without them. */
const links = new Map<string, string>();
const listeners = new Set<() => void>();
let running = false;
/** Whether this browser reads a phone's photos, once asked. */
let photosRead = false;
let touched = 0;
for (const name of ["pointermove", "pointerdown", "keydown", "wheel"]) window.addEventListener(name, () => void (touched = Date.now()), { passive: true, capture: true });

export const versionOf = (file: DriveFile) => `${file.id} ${file.headRevisionId ?? ""}`;

/** Whether a file has no picture, none drawn meanwhile either, and the person may give it one. */
export const lacksPicture = (file: DriveFile) =>
  !file.hasThumbnail && !links.has(versionOf(file)) && file.capabilities?.canEdit !== false && Number(file.size ?? 0) > 0;

/** Has the office draw a file, or draws it here, null for one neither does; whether the drive was given a picture. */
function drawing(file: DriveFile): (() => Promise<boolean>) | null {
  const person = personNow();
  if (isText(file.mimeType)) return async () => give(person, file, ofText((await api.contentText(file.id, TEXT_DRAWN, true)).text));
  if (isFilm(file.mimeType)) return async () => give(person, file, await firstScene(await api.contentLink(file.id, undefined, true), DRAW_WAIT));
  if (Number(file.size) > DRAWN_MOST) return null;
  if (isHeic(file.mimeType) && !photosRead) return null;
  if (isPicture(file.mimeType)) return async () => give(person, file, await pictureFrom(await api.contentLink(file.id, undefined, true), file.mimeType, DRAW_WAIT));
  if (!editorKnown(editorKind(file.mimeType))) return null;
  return () => askOffice(file, "picture", DRAW_WAIT).then((said) => said?.given === true);
}

const drawable = (file: DriveFile) => lacksPicture(file) && !file.trashed && !tried.has(versionOf(file)) && drawing(file) !== null;

const saves = () => (navigator as { connection?: { saveData?: boolean } }).connection?.saveData === true;
const phone = () => window.matchMedia("(max-width: 800px), (pointer: coarse) and (max-height: 500px)").matches;

/** Whether this page may have the office draw out of sight: one framed in another, such as a dialog in an editor, leaves it to the page it is in. */
export const mayDrawUnseen = () => window.top === window && !saves() && !phone();

/** Comes back when nothing is going up, the page is looked at and the person's hands rest. */
export async function quiet(): Promise<void> {
  while (uploadsLeft() > 0 || document.hidden || Date.now() - touched < REST || document.querySelector(".scrim, .menu-layer, .preview")) {
    await new Promise((next) => window.setTimeout(next, 400));
  }
  if ("requestIdleCallback" in window) await new Promise<void>((next) => window.requestIdleCallback(() => next(), { timeout: 2000 }));
}

/** Shows a file's picture, just given, wherever the file is shown without one. */
export async function showDrawn(id: string): Promise<void> {
  const file = await api.get(id).catch(() => null);
  if (!file?.thumbnailLink) return;
  links.set(versionOf(file), file.thumbnailLink);
  for (const listener of listeners) listener();
}

async function run(): Promise<void> {
  if (running || !mayDrawUnseen()) return;
  running = true;
  try {
    [photosRead] = await Promise.all([decodesHeic(), editorsAvailable()]);
    for (;;) {
      const waiting = [...seen.values(), ...uploaded].filter(drawable);
      // A film, a text or a picture takes a moment, an office file its editor's engine.
      const next = waiting.find((file) => editorKind(file.mimeType) === null) ?? waiting[0];
      if (!next) return;
      await quiet();
      // Gone from sight meanwhile, it waits until it is seen again; its preview may have given it one.
      if (!drawable(next) || !seen.has(next.id) && !uploaded.includes(next)) continue;
      tried.add(versionOf(next));
      if (await drawing(next)!().catch(() => false)) await showDrawn(next.id);
    }
  } finally {
    running = false;
  }
}

/** An office file was uploaded: it is drawn, unless many came with it. */
export function drawUploaded(file: DriveFile): void {
  if (!editorKind(file.mimeType)) return;
  uploaded = uploaded.filter((each) => !tried.has(versionOf(each)));
  if (uploaded.length >= UNSEEN_MOST) return;
  uploaded.push(file);
  void run();
}

/** The address of the picture drawn of a file while this page is open, undefined for none. */
export const drawnPicture = (file: DriveFile): string | undefined => links.get(versionOf(file));

/** The picture drawn of a file whose place (`box`) shows without one: drawn while it is in sight, undefined until then. */
export function useUnseenPicture(file: DriveFile, box: RefObject<HTMLElement | null>): string | undefined {
  const link = useSyncExternalStore((listener) => (listeners.add(listener), () => listeners.delete(listener)), () => drawnPicture(file));
  const latest = useRef(file);
  latest.current = file;
  const wanted = !file.hasThumbnail && (isFilm(file.mimeType) || isText(file.mimeType) || isPicture(file.mimeType) || editorKind(file.mimeType) !== null);
  useEffect(() => {
    const place = box.current;
    if (!wanted || !place) return;
    const { id } = file;
    const watch = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) seen.set(id, latest.current);
      else seen.delete(id);
      if (entry.isIntersecting) void run();
    });
    watch.observe(place);
    return () => {
      watch.disconnect();
      seen.delete(id);
    };
  }, [file.id, file.headRevisionId, wanted, box]);
  return file.hasThumbnail ? undefined : link;
}
