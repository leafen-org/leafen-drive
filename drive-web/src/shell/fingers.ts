// What a finger does in a list. A phone has no second click, no ⌘ and no ⇧: a tap opens an item, holding one picks it, and while
// items are picked so a tap adds one or takes it away. A mouse and a pen do what the list has for them (files/picking.ts, files/doubleClick.ts).
// It is heard at the list, before its items hear of it, so that they need nothing of their own for it.
import { useEffect, useRef, type RefObject } from "react";
import { flushSync } from "react-dom";
import { followPress } from "./followPress";

/** How long a finger stays on an item to pick it, and how far it may stray meanwhile. */
const HELD = 500;
const STRAY = 10;
/** Tapped twice as fast as this, an item is opened once: the second tap is not one on what has opened under the finger. */
const TWICE = 400;

export type Fingers<Item> = {
  /** The item a part of the list is of, null where it is of none. */
  at: (part: Element) => Item | null;
  /** Tapped, off its own buttons. It answers whether something opened. */
  tap: (item: Item) => boolean;
  /** Held. Without it a hold is the browser's to answer, as with the item's menu. */
  hold?: (item: Item) => void;
};

const stop = (event: Event) => (event.preventDefault(), event.stopPropagation());

/** Lets no second tap near a first one through for a moment, whatever stands there by then. */
function onceAt(first: MouseEvent): void {
  const again = (event: Event) => event instanceof MouseEvent && Math.hypot(event.clientX - first.clientX, event.clientY - first.clientY) < 4 * STRAY && stop(event);
  for (const kind of ["click", "dblclick"]) {
    window.addEventListener(kind, again, true);
    window.setTimeout(() => window.removeEventListener(kind, again, true), TWICE);
  }
}

/** Hears the fingers in `area`, which stands as long as the list's page does. */
export function useFingers<Item>(area: RefObject<HTMLElement | null>, fingers: Fingers<Item>): void {
  const latest = useRef(fingers);
  latest.current = fingers;
  useEffect(() => {
    const list = area.current;
    if (!list) return;
    // Whether the last press was a finger's, and whether it held an item, after which its end is no tap.
    let finger = false;
    let held = false;
    let leave = () => {};
    // An event that says what it was made with is believed; not every browser's click does.
    const byFinger = (event: Event) => ((event as PointerEvent).pointerType === undefined ? finger : (event as PointerEvent).pointerType === "touch");
    const itemOf = (event: Event) => (event.target instanceof Element ? latest.current.at(event.target) : null);
    const hold = (item: Item) => {
      if (!held) latest.current.hold?.(item);
      held = true;
    };
    const heard: { [Kind in "pointerdown" | "contextmenu" | "dragstart" | "click" | "dblclick"]: (event: HTMLElementEventMap[Kind]) => void } = {
      pointerdown: (event) => {
        leave();
        [finger, held] = [event.pointerType === "touch", false];
        const item = finger && event.isPrimary && latest.current.hold ? itemOf(event) : null;
        if (item === null) return;
        const timer = window.setTimeout(() => hold(item), HELD);
        // One that goes on moving scrolls the list.
        leave = followPress(event, (to) => Math.hypot(to.clientX - event.clientX, to.clientY - event.clientY) > STRAY && leave(), () => window.clearTimeout(timer));
      },
      // A browser says in its own time that an item is held: it asks for its menu, or picks it up to be dragged, with what is picked.
      contextmenu: (event) => {
        const item = byFinger(event) && latest.current.hold ? itemOf(event) : null;
        if (item !== null) (stop(event), hold(item));
      },
      dragstart: (event) => {
        const item = finger ? itemOf(event) : null;
        // Picked before the item says what is dragged.
        if (item !== null) flushSync(() => hold(item));
      },
      click: (event) => {
        if (!byFinger(event)) return;
        // Let go of after a hold, wherever: what was held may have moved from under the finger as it was picked.
        if (held) return stop(event);
        const item = itemOf(event);
        if (item === null) return;
        if ((event.target as Element).closest("button, a, input")) return;
        stop(event);
        if (latest.current.tap(item)) onceAt(event);
      },
      dblclick: (event) => {
        if (finger && itemOf(event) !== null) stop(event);
      },
    };
    const kinds = Object.entries(heard) as [string, (event: Event) => void][];
    for (const [kind, hear] of kinds) list.addEventListener(kind, hear, true);
    return () => {
      leave();
      for (const [kind, hear] of kinds) list.removeEventListener(kind, hear, true);
    };
  }, [area]);
}

/** The item of a list a part of it is of, by the ID its row or tile carries. */
export const itemOfRow = <Item extends { id: string }>(items: Item[] | null | undefined, part: Element): Item | null => {
  const id = part.closest<HTMLElement>("[data-id]")?.dataset.id;
  return items?.find((item) => item.id === id) ?? null;
};
