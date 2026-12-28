// The chips over a list: one line that scrolls under a round button at either
// end when the chips are wider than their room, and one stop of the keyboard's
// Tab, the arrow keys going from chip to chip and on to what clears them.
import { useCallback, useLayoutEffect, useRef, type FocusEvent, type KeyboardEvent, type ReactNode, type RefObject } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useRowEnds } from "./rowEnds";

/** The buttons the arrow keys go along: each chip's parts and what clears them, not a menu a chip opened nor one that can't be pressed. */
const stops = (bar: HTMLElement) =>
  [...bar.querySelectorAll<HTMLButtonElement>("button")].filter((button) => !button.disabled && !button.closest(".menu-layer, .chip-scroll"));

/** How far a press of a round button scrolls the chips: their room, less the button and its fellow at the other end. */
const PAGE_LESS = 64;

export function ChipRow({ bar, children, after }: {
  bar: RefObject<HTMLDivElement | null>; children: ReactNode; /** What stays after the chips' line: the button that clears them. */ after?: ReactNode;
}) {
  const row = useRef<HTMLDivElement>(null);
  // The button the keyboard was last at, which Tab comes back to.
  const stop = useRef(0);
  const ends = useRowEnds(row);
  const keep = useCallback((index: number) => {
    if (!bar.current) return;
    const all = stops(bar.current);
    stop.current = Math.max(0, Math.min(index, all.length - 1));
    all.forEach((button, at) => (button.tabIndex = at === stop.current ? 0 : -1));
  }, [bar]);
  // The chips change with what is asked: one stop again.
  useLayoutEffect(() => keep(stop.current));
  const onFocus = (event: FocusEvent<HTMLDivElement>) => {
    if (!bar.current || !(event.target instanceof HTMLButtonElement)) return;
    const at = stops(bar.current).indexOf(event.target);
    if (at >= 0) keep(at);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if ((event.key !== "ArrowLeft" && event.key !== "ArrowRight") || !bar.current || !(event.target instanceof HTMLButtonElement)) return;
    const all = stops(bar.current);
    const at = all.indexOf(event.target);
    if (at < 0) return;
    // The list's own arrows, which move along its rows, don't take it.
    event.preventDefault();
    event.stopPropagation();
    const ahead = (event.key === "ArrowRight") === (getComputedStyle(bar.current).direction !== "rtl");
    // The ends hold: the arrows go no further than the first and the last.
    all[Math.max(0, Math.min(all.length - 1, at + (ahead ? 1 : -1)))].focus();
  };
  const page = (ahead: boolean) => {
    const box = row.current;
    if (!box) return;
    const rtl = getComputedStyle(box).direction === "rtl";
    box.scrollBy({ left: (ahead !== rtl ? 1 : -1) * Math.max(box.clientWidth - PAGE_LESS, 40), behavior: "smooth" });
  };
  return (
    <div className="chip-bar" ref={bar} onFocus={onFocus} onKeyDown={onKeyDown}>
      <div className="chip-line">
        <div className="chip-row" ref={row}>
          {children}
        </div>
        {ends.back && (
          <span className="chip-scroll back">
            <button type="button" tabIndex={-1} className="chip-scroll-button" aria-label={t("chip.scrollBack")} onClick={() => page(false)}>
              <Icon name="left" size={20} />
            </button>
          </span>
        )}
        {ends.on && (
          <span className="chip-scroll on">
            <button type="button" tabIndex={-1} className="chip-scroll-button" aria-label={t("chip.scrollOn")} onClick={() => page(true)}>
              <Icon name="right" size={20} />
            </button>
          </span>
        )}
      </div>
      {after}
    </div>
  );
}
