// A few words that point at something on the screen the person hasn't met
// before, or is to press next: beside a place of the menu at the left, or under
// a button. It takes neither the keyboard nor a press from what is under it,
// moves with what it points at, and goes as that does.
import { useLayoutEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";
import "./balloon.css";

const WIDE = 280;
/** How far from the window's edge it stays, and from what it points at. */
const EDGE = 12, APART = 12;

export function Balloon({ to, side, children }: { /** What it points at, by its selector. */ to: string; side: "under" | "beside"; children: ReactNode }) {
  const [at, setAt] = useState<{ top: number; start: number; point: number } | null>(null);
  useLayoutEffect(() => {
    const place = () => {
      const box = document.querySelector<HTMLElement>(to)?.getBoundingClientRect();
      // Out of sight, as a menu folded away on a narrow window, there is nothing to point at.
      if (!box?.width || box.right <= 0 || box.left >= window.innerWidth) return setAt(null);
      const { start, end } = sidesOf(box), middle = (start + end) / 2;
      const from = side === "beside" ? end + APART : Math.max(EDGE, Math.min(middle - WIDE / 2, window.innerWidth - WIDE - EDGE));
      const next = { top: side === "beside" ? (box.top + box.bottom) / 2 : box.bottom + APART, start: from, point: middle - from };
      setAt((now) => (now && now.top === next.top && now.start === next.start && now.point === next.point ? now : next));
    };
    place();
    const again = window.setInterval(place, 500);
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    return () => (window.clearInterval(again), window.removeEventListener("resize", place), window.removeEventListener("scroll", place, true));
  }, [to, side]);
  return at && createPortal(
    <div className={`balloon ${side}`} role="status" style={{ top: at.top, insetInlineStart: at.start, width: WIDE, ["--at" as string]: `${at.point}px` }}>{children}</div>, document.body);
}
