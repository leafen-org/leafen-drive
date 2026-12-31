// The items of a list as they are dragged: what they are, for the rows they are
// carried from, drawn faint meanwhile, and the card under the pointer that says
// which they are — one's icon and name; of several, the one taken hold of on a
// pile, with how many. Without one a browser carries the whole row held, and
// that alone. A folder that takes none of them, one of them or one inside it
// among others, isn't shown as where they would go.
import { useSyncExternalStore, type DragEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";
import type { DriveFile } from "../api";
import { formatNumber } from "../i18n";
import { keptOutOf } from "./goesInto";

/** What a drag of the drive's own items is known by, over whatever it comes. */
export const DRAG_TYPE = "application/x-leafen-drive-items";

const none: ReadonlySet<string> = new Set();
let carried = none;
let items: DriveFile[] = [];
const hearers = new Set<() => void>();
const now = (files: DriveFile[], ids: ReadonlySet<string>) => ((items = files), (carried = ids), hearers.forEach((hear) => hear()));

/** The IDs of the items dragged now, none while nothing is. */
export const useCarried = (): ReadonlySet<string> =>
  useSyncExternalStore((hear) => (hearers.add(hear), () => void hearers.delete(hear)), () => carried);

/** Whether a folder would take what is dragged, all but itself; what another window's drag brings isn't known here, and may go. */
export const takesCarried = (folder: DriveFile): boolean => {
  const others = items.filter(({ id }) => id !== folder.id);
  return !items.length || (others.length > 0 && keptOutOf(others, folder) === null);
};

/**
 * How a drag ends; the row it began on may be gone by then, and hears of none, but no mouse moves while one is on. The
 * move that began it may be told after it: one from before the drag ends nothing.
 */
const ENDS = ["dragend", "drop", "mousemove", "mousedown"];

/** Takes hold of items: `held` is the one under the pointer, in the row or tile the event is of. */
export function carry(event: DragEvent, held: DriveFile, files: DriveFile[]): void {
  const ids = files.map(({ id }) => id);
  event.dataTransfer.setData(DRAG_TYPE, JSON.stringify(ids));
  event.dataTransfer.effectAllowed = "move";
  const card = dragCard(event.currentTarget.querySelector(".kind-icon"), held.name, ids.length);
  document.body.append(card);
  const face = card.firstElementChild!.getBoundingClientRect(), box = card.getBoundingClientRect();
  // Held by the corner it begins at, wherever along a wide row it was taken: what it is let go on is read before it and over it.
  event.dataTransfer.setDragImage(card, startOf(face) - box.left, face.top - box.top);
  // The browser has its picture once the event is over.
  window.setTimeout(() => card.remove());
  now(files, new Set(ids));
  const ended = ({ type, timeStamp }: Event) => {
    if (type === "mousemove" && timeStamp <= event.nativeEvent.timeStamp) return;
    ENDS.forEach((name) => window.removeEventListener(name, ended, true));
    now([], none);
  };
  ENDS.forEach((name) => window.addEventListener(name, ended, true));
}

/** The card itself (files.css): out of the window's sight, as a browser draws only what stands on the page. */
export function dragCard(icon: Element | null, name: string, count: number): HTMLElement {
  const part = (className: string, ...holds: (Node | string)[]) => {
    const made = document.createElement("span");
    made.className = className;
    made.append(...holds);
    return made;
  };
  const words = part("", name);
  words.dir = "auto";
  const card = part(`drag-card${count > 1 ? " several" : ""}`, part("drag-card-face", ...(icon ? [icon.cloneNode(true)] : []), words));
  if (count > 1) card.append(part("drag-card-count", formatNumber(count)));
  card.setAttribute("aria-hidden", "true");
  return card;
}
