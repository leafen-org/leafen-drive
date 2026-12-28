// What is dragged over the drive, its own items or the computer's files: when
// it is no longer over the place that says it is, and how a list goes on under
// it near its ends. Every list follows a drag by these.
import { useEffect, useRef, type DragEvent as DragOn, type RefObject } from "react";

/** Whether a drag leaves the element that hears it, not only one part of it for another. */
export const leaves = (event: DragOn): boolean => !event.currentTarget.contains(event.relatedTarget as Node | null);

/**
 * How long a drag that says nothing more is still taken to be here: one held still says so several times a second. One that left
 * with nowhere said it went to is out of the window, unless it says otherwise at once, as where no browser names the place.
 */
const HELD = 1000;
const OUT = 200;

/** Follows a drag over the window: `over` as it moves or is held, `gone` once it is dropped, given up (Esc) or `outIn` after it left the window. */
function followDrag(over: (event: DragEvent) => void, gone: () => void, outIn = OUT): () => void {
  let out = 0;
  const goneIn = (time: number) => (window.clearTimeout(out), (out = window.setTimeout(gone, time)));
  const held = (event: DragEvent) => (goneIn(HELD), over(event));
  const left = (event: DragEvent) => event.relatedTarget === null && goneIn(outIn);
  const ended = () => (window.clearTimeout(out), gone());
  const heard = { dragover: held, dragleave: left, drop: ended, dragend: ended };
  for (const [name, hear] of Object.entries(heard)) window.addEventListener(name, hear as EventListener, true);
  return () => {
    window.clearTimeout(out);
    for (const [name, hear] of Object.entries(heard)) window.removeEventListener(name, hear as EventListener, true);
  };
}

/**
 * Calls `off` as a drag is no longer over a place, wherever it went or however it ended, so the place lets go of what it showed for it.
 * One of many places listens only while a drag is `over` it.
 */
export function useDraggedOff(place: RefObject<HTMLElement | null>, off: () => void, over = true): void {
  const now = useRef(off);
  now.current = off;
  useEffect(() => {
    if (over) return followDrag((event) => void (place.current?.contains(event.target as Node) || now.current()), () => now.current());
  }, [place, over]);
}

/**
 * Has a list go on by itself at so many pixels a second, till told another pace: 0 as it stops. It says where the list stands in
 * every frame itself: at the very ends a browser's own scrolling would have it leap. `moved` hears each step of it.
 */
export function motor(list: () => HTMLElement | null, moved?: () => void): (pace: number) => void {
  let pace = 0, frame = 0, at = 0, last = 0;
  const go = (time: number) => {
    const box = list();
    if (!box || !pace) return void (frame = 0);
    at = Math.min(Math.max(at + (pace * Math.max(time - last, 0)) / 1000, 0), box.scrollHeight - box.clientHeight);
    last = time;
    box.scrollTop = at;
    moved?.();
    frame = requestAnimationFrame(go);
  };
  return (next) => {
    const box = list();
    pace = next;
    if (!box || !pace || frame) return;
    at = box.scrollTop;
    last = performance.now();
    frame = requestAnimationFrame(go);
  };
}

/** How far from its end a list starts to go on, and how fast there: so many pixels a second for each pixel nearer, no faster past the end. */
const NEAR = 100;
const PACE = 4.75;
const pull = (room: number) => Math.min(Math.max(NEAR - room, 0), NEAR) * PACE;

/** A list goes on under what is held near its ends, or straight over or under it, so that it reaches what is out of sight. */
export function useScrolledByDrag(list: RefObject<HTMLElement | null>): void {
  useEffect(() => {
    const goOn = motor(() => list.current);
    const over = (event: DragEvent) => {
      const box = list.current, target = event.target as Element;
      if (!box) return;
      const { left, right, top, bottom } = box.getBoundingClientRect();
      // Over the view it is the list of, the page's ground around it or the bar at its top: not over another part of the page, nor a window on it.
      const here = event.clientX >= left && event.clientX < right && (box.parentElement?.contains(target) || target.contains(box) || target.closest(".header"));
      goOn(here ? pull(bottom - event.clientY) - pull(event.clientY - top) : 0);
    };
    const stop = followDrag(over, () => goOn(0), 0);
    return () => (stop(), goOn(0));
  }, [list]);
}
