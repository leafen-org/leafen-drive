// Where a notice stands: at the page's foot, or, told in a window that has its
// notices at its own, at that window's for as long as it is open. The window
// says where it is as it opens, as it grows or the page does, and as it goes,
// so that what it told is never left where it was.
import { useLayoutEffect, useSyncExternalStore, type RefObject } from "react";

/** A window's foot: its middle across, and its lower edge. */
type Foot = { middle: number; bottom: number };

/** The windows open now with notices of their own, the last opened last. */
const windows: HTMLElement[] = [];
const hearing = new Set<() => void>();
let foot: Foot | null = null;

function look(): void {
  const box = windows.at(-1)?.getBoundingClientRect();
  const now = box ? { middle: box.left + box.width / 2, bottom: box.bottom } : null;
  if (now?.middle === foot?.middle && now?.bottom === foot?.bottom) return;
  foot = now;
  for (const hear of hearing) hear();
}

/** For a window with its notices at its foot, unless `not`. */
export function useNoticesHere(box: RefObject<HTMLElement | null>, not: boolean): void {
  useLayoutEffect(() => {
    const at = box.current;
    if (!at || not) return;
    windows.push(at);
    const watch = new ResizeObserver(look);
    watch.observe(at);
    window.addEventListener("resize", look);
    look();
    return () => {
      windows.splice(windows.indexOf(at), 1);
      watch.disconnect();
      window.removeEventListener("resize", look);
      look();
    };
  }, [box, not]);
}

/** Whether what is told now is told in such a window. */
export const toldInWindow = (): boolean => windows.length > 0;

/** The foot of such a window, while one is open. */
export const useWindowFoot = (): Foot | null =>
  useSyncExternalStore((hear) => (hearing.add(hear), () => void hearing.delete(hear)), () => foot);
