// A comment the person opens — its card or its words pressed, one just sent, one an address names, one come back to with
// its file — comes into sight with the part it is about. Neither may stand yet as it is opened: its page is drawn after,
// on a slow line long after, and its card finds its place by it. So it is brought there each time they move, till the
// person moves in the document themselves. Nothing else moves the document: what others write, a reply, one resolved.
import { useCallback, useEffect, useRef, type RefObject } from "react";

const theirs = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/**
 * Answers what brings a comment into sight, null for none. `parted` says whether it is about a part of the document, of
 * which nothing is known till it is read; what is `placed` changes as anything it stands by does.
 */
export function useCommentInSight(doc: RefObject<HTMLElement | null>, parted: (id: string) => boolean | undefined, placed: unknown[]): (id: string | null) => void {
  const wanted = useRef<string | null>(null);
  const bring = useCallback((id: string | null) => void (wanted.current = id), []);
  useEffect(() => {
    const letGo = () => bring(null);
    theirs.forEach((kind) => window.addEventListener(kind, letGo, { capture: true, passive: true }));
    return () => theirs.forEach((kind) => window.removeEventListener(kind, letGo, true));
  }, [bring]);
  useEffect(() => {
    if (!wanted.current) return;
    // The cards take their places by what was just drawn first.
    const frame = requestAnimationFrame(() => {
      const id = wanted.current, stage = doc.current?.closest<HTMLElement>(".pv-stage"), part = id === null ? undefined : parted(id);
      if (id === null || !stage || part === undefined) return;
      const of = (kind: "mark" | "card") => stage.parentElement?.querySelector<HTMLElement>(`[data-${kind}="${CSS.escape(id)}"]`);
      const mark = of("mark"), card = of("card");
      if (part && !mark) return;
      const { top, bottom } = stage.getBoundingClientRect(), box = mark?.getBoundingClientRect();
      // In a narrow window the comments cover the lower part of the document: its part stands in the middle of what is left.
      const over = bottom - (stage.parentElement?.querySelector(".pv-comment-sheet")?.getBoundingClientRect().top ?? bottom);
      if (mark && box && (box.top < top || box.bottom > bottom - over)) {
        mark.style.scrollMarginBlockEnd = `${over}px`;
        mark.scrollIntoView({ block: "center", inline: "nearest" });
      }
      // It is where it goes, not on its way there.
      card?.getAnimations().forEach((move) => move.finish());
      card?.scrollIntoView({ block: "nearest", inline: "nearest" });
    });
    return () => cancelAnimationFrame(frame);
  }, placed); // eslint-disable-line react-hooks/exhaustive-deps
  return bring;
}

/**
 * How far down its column a card stands to be whole in the window, as near as it may be to where it is asked: what is
 * written in it, and the button that sends it, are seen however low its part is. Its scroll margins are the room it keeps.
 */
export function withinWindow(card: HTMLElement, top: number): number {
  const stage = card.closest<HTMLElement>(".pv-stage"), column = card.offsetParent;
  if (!stage || !column) return top;
  const first = stage.getBoundingClientRect().top - column.getBoundingClientRect().top, room = getComputedStyle(card);
  const [over, under] = [parseFloat(room.scrollMarginTop) || 0, parseFloat(room.scrollMarginBottom) || 0];
  return Math.max(Math.min(top, first + stage.clientHeight - under - card.offsetHeight), Math.min(top, first + over));
}
