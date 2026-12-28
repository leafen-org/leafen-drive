// What is told of what was made and changed here without the server, once it
// has got there: all that went at one time in one notice, each file by its
// name, as a notice takes the place of the one before; and with what went in
// copies — another version of its file come in meanwhile, or the file no longer
// the person's to change, or to open —, which of those it was and the way to them.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { editorAddress } from "../files/editors";
import { showTogether } from "../files/wayTo";
import { sentences, t, type MessageKey } from "../i18n";
import { listed } from "../i18n/joined";
import { openPlace } from "../shell/openPlace";
import type { ToastAction } from "../state";
import type { Sent } from "./changes";

/** How many files a notice names before the rest are counted. */
const NAMED = 5;

/** Each way one goes, and how one and several that went so are told of. */
const said: readonly (readonly [(sent: Sent) => boolean, one: MessageKey, several: MessageKey])[] = [
  [({ how, since }) => how === "copied" && since !== "read" && since !== "away", "offline.sentCopy", "offline.sentCopies"],
  [({ how, since }) => how === "copied" && since === "read", "offline.sentCopyRead", "offline.sentCopiesRead"],
  [({ how, since }) => how === "copied" && since === "away", "offline.sentCopyAway", "offline.sentCopiesAway"],
  [({ how }) => how === "left", "offline.sentLeft", "offline.sentLefts"],
  [({ how }) => how === "kept", "offline.sentKept", "offline.sentKepts"],
  [({ how }) => how === "rooted", "offline.sentRoot", "offline.sentRoots"],
  [({ how }) => how === "saved", "offline.sent", "offline.sentAll"],
];

export function sentSaid(sent: Sent[]): string {
  return sentences(said.map(([went, one, several]) => {
    const names = sent.filter((each) => went(each)).map(({ change }) => fileNameInLine(change.facts.name ?? ""));
    const { length: count } = names;
    return count > 0 && t(count > 1 ? several : one,
      { count, name: names[0], names: count > NAMED ? t("upload.namesMore", { names: listed(names.slice(0, NAMED)), count: count - NAMED }) : listed(names) });
  }));
}

/** Opens the copy, or shows them all picked where they are. */
export function sentShown(sent: Sent[], root: string): ToastAction[] | undefined {
  const copies = sent.filter(({ copy }) => copy);
  if (copies.length > 1) return [{ label: t("offline.showCopies"), run: () => void showTogether(copies.map(({ copy }) => copy!), root) }];
  const [one] = copies;
  const address = one && editorAddress({ id: one.copy!, mimeType: one.change.facts.mimeType });
  return address ? [{ label: t("offline.openCopy"), run: () => openPlace(address) }] : undefined;
}

/** What went and wasn't told of yet, and how it is told. */
let untold: Sent[] = [];
let tellAll: (sent: Sent[]) => void = () => undefined;

function look(): void {
  if (document.hidden) return;
  document.removeEventListener("visibilitychange", look);
  const all = untold;
  untold = [];
  if (all.length) tellAll(all);
}

/**
 * Tells of what went as the page is looked at: one tab sends for all of them, and it may be behind another. What goes at
 * several times until then, as a connection comes and goes, is told together; a file saved more than once, once.
 */
export function onceSeen(sent: Sent[], tell: (sent: Sent[]) => void): void {
  const again = new Set(sent.map(({ change }) => change.fileId));
  untold = [...untold.filter(({ how, change }) => how !== "saved" || !again.has(change.fileId)), ...sent];
  tellAll = tell;
  document.addEventListener("visibilitychange", look);
  look();
}
