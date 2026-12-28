// A picture swiped across with a finger goes on to the file beside it, as a
// phone's own photos do. Where the stage has more to scroll to that way, as
// the comments beside a picture, the finger scrolls to it first; a page the
// browser itself has made larger is moved about.
import { useEffect, useRef, type RefObject } from "react";
import { inlineSign } from "@leafen/shared-web/readingSides";

/** How far across a finger goes on, and how much more across than up or down: less is a press or a scroll. */
const FAR = 48;
const ACROSS = 1.5;

type Step = (() => void) | null | undefined;

/** `on`: whether what the stage shows is swiped at all: a picture made larger is moved by the finger. */
export function useSwipe(stage: RefObject<HTMLElement | null>, on: boolean, previous: Step, next: Step): void {
  const steps = useRef({ previous, next });
  steps.current = { previous, next };
  useEffect(() => {
    const box = stage.current;
    if (!box || !on) return;
    let from: { x: number; y: number; back: boolean; on: boolean } | null = null;
    const start = ({ touches, target }: TouchEvent) => {
      const own = target instanceof Element && target.closest("article, button");
      // The place kept for a bar that isn't drawn is none it scrolls by.
      const at = Math.abs(box.scrollLeft), most = box.scrollWidth - box.offsetWidth;
      from = touches.length === 1 && !own && (window.visualViewport?.scale ?? 1) < 1.01
        ? { x: touches[0].clientX, y: touches[0].clientY, back: at < 1, on: at > most - 1 } : null;
    };
    const end = ({ changedTouches: [touch] }: TouchEvent) => {
      if (!from) return;
      const across = (touch.clientX - from.x) * inlineSign(), down = touch.clientY - from.y, { back, on: ahead } = from;
      from = null;
      if (Math.abs(across) < FAR || Math.abs(across) < ACROSS * Math.abs(down)) return;
      if (across < 0 ? ahead : back) (across < 0 ? steps.current.next : steps.current.previous)?.();
    };
    const drop = () => void (from = null);
    box.addEventListener("touchstart", start, { passive: true });
    box.addEventListener("touchend", end, { passive: true });
    box.addEventListener("touchcancel", drop, { passive: true });
    return () => {
      box.removeEventListener("touchstart", start);
      box.removeEventListener("touchend", end);
      box.removeEventListener("touchcancel", drop);
    };
  }, [stage, on]);
}
