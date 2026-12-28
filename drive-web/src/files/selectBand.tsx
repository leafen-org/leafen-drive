// The box drawn from an empty part of a list picks the items it crosses. It
// stays where it began on the list as that scrolls, and past the list's end
// has it go on, the faster the farther.
import { useCallback, useEffect, useRef, type MouseEvent as Press, type ReactNode } from "react";
import { motor } from "../shell/dragged";

/** How fast a list goes on: so many pixels a second for each pixel the pointer is past its end. */
const PACE = 10;

const within = (at: number, from: number, to: number) => Math.min(Math.max(at, from), to);

/** The part of the window a list shows its items in: under its columns' heads, before its scroll bar. */
function shownPart(list: HTMLElement) {
  const { left, top } = list.getBoundingClientRect();
  return { left, right: left + list.clientWidth, top: top + (parseFloat(getComputedStyle(list).scrollPaddingTop) || 0), bottom: top + list.clientHeight };
}

export function useSelectBand(selected: Set<string>, setSelected: (ids: Set<string>) => void): {
  /** Hears a press on the view. */ begin: (event: Press) => void;
  /** Whether the click just heard ended drawing the box, which keeps what the box picked. */ ended: () => boolean;
  /** The box, to stand in the list. */ box: ReactNode;
} {
  const box = useRef<HTMLDivElement>(null);
  const drawn = useRef(false);
  const stop = useRef<() => void>(undefined);
  useEffect(() => () => stop.current?.(), []);

  const begin = (event: Press) => {
    drawn.current = false;
    const start = event.target as HTMLElement;
    const list = start.closest<HTMLElement>(".view-scroll");
    if (event.button !== 0 || !list || start.closest("[data-id], button, input, .setup")) return;
    // Pressed on the list's scroll bar, it scrolls.
    const across = event.nativeEvent.offsetX;
    if (start === list && (across < 0 || across >= list.clientWidth)) return;

    const frame = list.getBoundingClientRect();
    const from = { x: event.clientX - frame.left + list.scrollLeft, y: event.clientY - frame.top + list.scrollTop };
    const kept = event.metaKey || event.ctrlKey ? selected : new Set<string>();
    let pointer = { x: event.clientX, y: event.clientY }, crossed = new Set<string>();

    /** Draws the box as far as the pointer, no farther than the list shows, and picks what it crosses: what it newly does. */
    const draw = (): DOMRect[] => {
      if (!drawn.current) return [];
      const { left, top } = list.getBoundingClientRect(), shown = shownPart(list);
      const began = { x: from.x + left - list.scrollLeft, y: from.y + top - list.scrollTop };
      const to = { x: within(pointer.x, shown.left, shown.right), y: within(pointer.y, shown.top, shown.bottom) };
      const [x, right] = [Math.min(began.x, to.x), Math.max(began.x, to.x)], [y, bottom] = [Math.min(began.y, to.y), Math.max(began.y, to.y)];
      if (box.current) {
        const style = { left: x - left + list.scrollLeft, top: y - top + list.scrollTop, width: right - x, height: bottom - y };
        for (const [name, size] of Object.entries(style)) box.current.style.setProperty(name, `${size}px`);
        box.current.hidden = false;
      }
      const now = new Set<string>(), fresh: DOMRect[] = [];
      for (const item of list.querySelectorAll<HTMLElement>("[data-id]")) {
        const at = item.getBoundingClientRect(), id = item.dataset.id ?? "";
        if (at.right <= x || at.left >= right || at.bottom <= y || at.top >= bottom) continue;
        now.add(id);
        if (!crossed.has(id)) fresh.push(at);
      }
      if (fresh.length || now.size !== crossed.size) setSelected(new Set([...kept, ...now]));
      crossed = now;
      return fresh;
    };
    /** Has the list show the whole of an item the pointer has come to, one cut at the end it goes to. */
    const show = (items: DOMRect[]) => {
      const shown = shownPart(list), began = from.y + list.getBoundingClientRect().top - list.scrollTop;
      const by = pointer.y >= began
        ? Math.max(...items.map((item) => Math.min(item.bottom - shown.bottom, item.top - shown.top)), 0)
        : Math.min(...items.map((item) => Math.max(item.top - shown.top, item.bottom - shown.bottom)), 0);
      if (by) list.scrollTop += by;
    };
    const goOn = motor(() => list, draw);
    const moved = (move: MouseEvent) => {
      // Let go where the page didn't hear it.
      if (!(move.buttons & 1)) return void stop.current?.();
      const [x, y] = [move.clientX, move.clientY];
      if (!drawn.current && Math.abs(x - event.clientX) < 4 && Math.abs(y - event.clientY) < 4) return;
      drawn.current = true;
      pointer = { x, y };
      const { top, bottom } = shownPart(list), past = y - within(y, top, bottom), fresh = draw();
      goOn(past * PACE);
      if (!past) show(fresh);
    };
    // The words it goes over aren't picked with the items: a press on them would drag them, and draw no box.
    const heard = { mousemove: moved, mouseup: () => stop.current?.(), selectstart: (words: Event) => words.preventDefault() };
    stop.current?.();
    stop.current = () => {
      stop.current = undefined;
      goOn(0);
      if (box.current) box.current.hidden = true;
      list.removeEventListener("scroll", draw);
      for (const [name, hear] of Object.entries(heard)) window.removeEventListener(name, hear as EventListener);
    };
    list.addEventListener("scroll", draw);
    for (const [name, hear] of Object.entries(heard)) window.addEventListener(name, hear as EventListener);
  };
  const ended = useCallback(() => {
    const was = drawn.current;
    drawn.current = false;
    return was;
  }, []);
  return { begin, ended, box: <div className="select-band" ref={box} hidden aria-hidden /> };
}
