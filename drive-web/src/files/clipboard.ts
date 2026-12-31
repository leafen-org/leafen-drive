// The drive's clipboard for items, by ⌘C, ⌘X, ⇧⌘C and ⌘V: the items go to the
// system clipboard as links — in two forms, each item's name linked to its
// address (⌘C, ⌘X) or its address with its name as the plain text (⇧⌘C) — so
// they paste as links in a page, a message or another app, and paste as items
// in a folder of the drive, in this tab or another. A paste in the drive reads
// the items from what the clipboard holds at that moment: copies for a copy, a
// move for a cut, shortcuts for ⇧⌘V. ⇧⌘V brings the plain text alone in most
// browsers, and names no items: which items it was copied with, this browser
// keeps for all its tabs (COPIED). Where the system clipboard can't be written,
// the items wait in the page.
import { copyParts } from "@leafen/shared-web/copyParts";
import { api, type DriveFile } from "../api";

/** The note in what is copied that names the items: read back on a paste. */
const NOTE = "Leafen drive items:";
/** The items last copied or cut in this browser, and the mark of the plain text they went to the clipboard as. */
const COPIED = "leafen:drive:copied";

type Held = { files: DriveFile[]; cut: boolean };
type Named = { ids: string[]; cut: boolean };
export type Words = { text: string; html: string };

/** What is held, and whether it is still on its way to the clipboard. */
let held: (Held & { going: boolean }) | null = null;
/** Whether the system clipboard took the items held, so a paste goes by what it holds now. */
let written = false;
/** The note of a cut already pasted: a cut is pasted once, though the clipboard still holds it. */
let spent = "";

const escape = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

/** The items as they go on the clipboard: links one a line in the text, linked names one a line in the page form. */
export function wordsOf(files: DriveFile[], link: (file: DriveFile) => string, cut: boolean, titles: boolean): Words {
  const note = JSON.stringify({ ids: files.map((file) => file.id), cut });
  const links = files.map((file) => {
    const address = escape(link(file));
    return `<a href="${address}">${titles ? address : escape(file.name)}</a>`;
  });
  return {
    text: (titles ? files.map((file) => file.name) : files.map(link)).join("\r\n"),
    html: `<!-- ${NOTE}${note} --><html><head></head><body>${links.join("<br>")}</body></html>`,
  };
}

/** Holds items copied or cut, and puts their words on the system clipboard; called from the key's press itself. */
export function hold(files: DriveFile[], cut: boolean, words: Words): void {
  const now = { files, cut, going: true };
  held = now;
  written = false;
  spent = "";
  try {
    localStorage.setItem(COPIED, JSON.stringify({ ids: files.map((file) => file.id), cut, mark: markOf(words.text) }));
  } catch {
    // No room to keep it: another tab's ⇧⌘V finds nothing.
  }
  void copyParts({ "text/plain": words.text, "text/html": words.html }).then((done) => {
    now.going = false;
    if (held === now) written = done;
  });
}

/** Whether items copied or cut are held here, to paste where the browser brings no paste. */
export const holds = () => held !== null;

/**
 * The items a paste brings: those the clipboard names, or its plain text was
 * copied with where the browser pastes that alone, as Chrome does for ⇧⌘V;
 * else, where the system clipboard couldn't take them, those held here. `paste` is null where the
 * browser brought none to read (WebKit has none outside a text field): then
 * what is held here is all there is to go by. So it is while the items just
 * held are on their way to the clipboard, which has what was copied before.
 */
export async function pastedItems(paste: Words | null): Promise<Held | null> {
  if (paste === null || held?.going) {
    if (held?.cut) spent = JSON.stringify({ ids: held.files.map((file) => file.id), cut: true });
    return held;
  }
  const named = paste.html ? noteIn(paste.html) : copiedAs(paste.text);
  if (!named) return written ? null : held;
  const note = JSON.stringify(named);
  if (named.cut && note === spent) return null;
  if (named.cut) spent = note;
  const same = held && held.files.length === named.ids.length && held.files.every((file, index) => file.id === named.ids[index]);
  const files = same && held ? held.files : (await Promise.all(named.ids.map((id) => api.get(id).catch(() => null)))).filter((file): file is DriveFile => file !== null);
  return files.length ? { files, cut: named.cut } : null;
}

/** A text told from others without keeping it, as it may be the items' names: its length, and a number from its letters. By its lines, however the clipboard parts them. */
function markOf(text: string): string {
  const lines = text.replace(/\r\n?/g, "\n");
  let sum = 0;
  for (let at = 0; at < lines.length; at += 1) sum = (sum * 31 + lines.charCodeAt(at)) % 4_294_967_291;
  return `${lines.length}.${sum}`;
}

/** The items a plain text was copied with, where it is the one last copied in this browser's drive. */
function copiedAs(text: string): Named | null {
  if (!text) return null;
  try {
    const kept = JSON.parse(localStorage.getItem(COPIED) ?? "null") as { ids?: unknown; cut?: unknown; mark?: unknown } | null;
    return kept?.mark === markOf(text) ? namedIn(kept) : null;
  } catch {
    return null;
  }
}

function noteIn(html: string): Named | null {
  const at = html.indexOf(NOTE);
  if (at < 0) return null;
  const end = html.indexOf("-->", at);
  try {
    return namedIn(JSON.parse(html.slice(at + NOTE.length, end < 0 ? undefined : end)) as { ids?: unknown; cut?: unknown });
  } catch {
    return null;
  }
}

function namedIn(note: { ids?: unknown; cut?: unknown }): Named | null {
  const ids = Array.isArray(note.ids) ? note.ids.filter((id): id is string => typeof id === "string" && id.length > 0 && id.length < 200) : [];
  return ids.length ? { ids: ids.slice(0, 1000), cut: note.cut === true } : null;
}

/** A cut is pasted once; what was copied can be pasted again. */
export function pasted(cut: boolean): void {
  if (!cut) return;
  held = null;
  written = false;
}
