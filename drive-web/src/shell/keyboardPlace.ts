// The one way the keyboard goes back where it was, as what took it — a dialog,
// a menu, the preview, the search box — goes: to the part of the page that had
// it as that was first drawn, before a field of its own took it. A part gone
// meanwhile leaves it to what stood under it: an item of a list to the list
// (files/listKeyboard.ts), one of a menu or a dialog to where those had it from.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { sendList } from "./keys";

export type Place = { part: HTMLElement | null; inList: boolean; under: Place | null; /** Not gone back to: what had the keyboard goes on to another list (goOn). */ left?: boolean };

/** Where each of what is open over the page has the keyboard from, the last opened last. */
const open: Place[] = [];
/** That of the last closed, till it has gone back: what opens in its place has it from there too. */
let leaving: Place | null = null;

export const heldByNone = () => document.activeElement === null || document.activeElement === document.body;

/** Where the keyboard is now, or was: `from`, the part that has just lost it. */
export function placeNow(from: EventTarget | null = document.activeElement): Place {
  const part = from instanceof HTMLElement && from !== document.body ? from : null;
  return { part, inList: Boolean(part?.closest("[data-id], .selection-bar")), under: open[open.length - 1] ?? leaving };
}

/** What is on top goes on to another list as it closes: the keyboard is that list's to take, and not brought back where it was. */
export function goOn(): void {
  const top = open[open.length - 1];
  if (top) top.left = true;
}

/** Takes the keyboard back to a place, unless another part has it. */
export function goBack(place: Place): void {
  if (place.left) return;
  // Not past one still open: it keeps the keyboard within itself.
  for (let at: Place | null = place; at && heldByNone() && !open.includes(at); at = at.under) {
    if (at.part?.isConnected) at.part.focus({ preventScroll: true });
    if (heldByNone() && at.inList) sendList("back");
  }
}

/** For what takes the keyboard while it is open: it goes back as it closes — before a dialog under it, which would take it to its first field, looks. */
export function useKeyboardBack(): void {
  const [place] = useState(() => placeNow());
  useLayoutEffect(() => {
    open.push(place);
    return () => {
      open.splice(open.indexOf(place), 1);
      leaving = place;
      window.setTimeout(() => {
        if (leaving === place) leaving = null;
        goBack(place);
      });
    };
  }, [place]);
}

// A press beside a window, a card or a question takes the keyboard from no part of it: what the press closes gives it back,
// and what it brings — changes left unsaved, to discard? — has taken it by then.
document.addEventListener("mousedown", (event) => {
  if (event.target instanceof Element && event.target.classList.contains("scrim")) event.preventDefault();
});

/** Each of what covers the page, by its turn as it opened: the greatest is on top. */
const covers = new Set<number>();
let turns = 0;

/**
 * For what covers the page: the keyboard, once nothing on the page has it, goes back into it — into the one on top, which
 * may be a question over another window. Only while the page has the keyboard at all: one gone to another window, or to the
 * page this one is framed in, is the person's there, and two pages framed side by side would take it from each other
 * without end. Coming back here, it goes on where it was.
 */
export function useKeyboardHeld(back: () => void): void {
  const latest = useRef(back);
  latest.current = back;
  // Taken as it is first drawn: a window's before that of a question drawn with it.
  const [turn] = useState(() => ++turns);
  useEffect(() => {
    let left: EventTarget | null = null;
    covers.add(turn);
    const look = (event: FocusEvent) => void window.setTimeout(() => {
      // What closes over it takes the keyboard back itself, to where it had it from: looked at again once it has.
      if (leaving) return look(event);
      if (!document.hasFocus()) return void (left = event.target);
      const [was, none] = [left, heldByNone()];
      left = null;
      if (none && was instanceof HTMLElement && was.isConnected) was.focus({ preventScroll: true });
      if (heldByNone() && turn === Math.max(...covers)) latest.current();
    });
    window.addEventListener("focusout", look);
    window.addEventListener("focus", look);
    return () => {
      covers.delete(turn);
      window.removeEventListener("focusout", look);
      window.removeEventListener("focus", look);
    };
  }, [turn]);
}

/** useKeyboardBack as a part of what a page draws only while it asks something. */
export function KeyboardBack(): null {
  useKeyboardBack();
  return null;
}

/**
 * For what a page draws in place of the part that opened it — a description written where its button stood, a label
 * picked there, a setting changed in its row —, drawn beside it and gone with it: that part is another by then, so the
 * keyboard goes to what `stands` there again, unless something else has it.
 */
export function KeyboardInPlace({ stands }: { stands: () => HTMLElement | null | undefined }): null {
  const latest = useRef(stands);
  latest.current = stands;
  useLayoutEffect(() => () => void window.setTimeout(() => heldByNone() && latest.current()?.focus({ preventScroll: true })), []);
  return null;
}
