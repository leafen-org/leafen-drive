// Whether a line that scrolls sideways has more of itself out of sight before
// what is seen of it and after.
import { useCallback, useEffect, useLayoutEffect, useState, type RefObject } from "react";

export function useRowEnds(row: RefObject<HTMLElement | null>): { back: boolean; on: boolean } {
  const [ends, setEnds] = useState({ back: false, on: false });
  const measure = useCallback(() => {
    const box = row.current;
    if (!box) return;
    const gone = Math.abs(box.scrollLeft);
    const back = gone > 1;
    const on = gone < box.scrollWidth - box.clientWidth - 1;
    setEnds((was) => (was.back === back && was.on === on ? was : { back, on }));
  }, [row]);
  // What stands in it changes with what is drawn.
  useLayoutEffect(measure);
  useEffect(() => {
    const box = row.current;
    if (!box) return;
    // Measured the frame after a change of size, so what is shown at its ends changes nothing in the same round of observing.
    let frame = 0;
    const later = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(measure);
    };
    const seen = new ResizeObserver(later);
    seen.observe(box);
    box.addEventListener("scroll", measure, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      seen.disconnect();
      box.removeEventListener("scroll", measure);
    };
  }, [measure, row]);
  return ends;
}
