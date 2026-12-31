// A view of the drive in two parts: what names it, narrows it or says what is
// picked stands still, and its list alone scrolls, under that. So nothing of a
// list shows over or beside a bar, however tall the view's head is and
// whatever stands in it.
import { useLayoutEffect, useRef, type ReactNode, type SyntheticEvent } from "react";
import { useScrolledByDrag } from "./dragged";

/** What stands still over the list: the view's head, and its chips, search or pick under that. */
export function ViewTop({ children }: { children: ReactNode }) {
  return <div className="view-top">{children}</div>;
}

/** What scrolls: from its top again once it is the list of another place (`of`), a folder opened from a folder. */
export function ViewList({ of, children }: { of?: string; children: ReactNode }) {
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => void list.current?.scrollTo(0, 0), [of]);
  useScrolledByDrag(list);
  return <div className="view-scroll" ref={list}>{children}</div>;
}

/** A view's ground: the view and its list, and what lays cards out in it, whose own part is the room between them, with nothing after the last. */
const ground = ".file-view, .view-scroll, .view-scroll > section, .section-row, .folder-cards, .file-grid, .file-grid > :empty";

/** Whether a press is on the list's own ground — under its items, between them or anywhere on an empty page —, not on an item, a button or a part of its own. */
export const onGround = (event: SyntheticEvent): boolean =>
  event.target instanceof Element && event.target.closest(".view-scroll") !== null &&
  event.target.closest("[data-id], button, a, input, .file-head, .sort-row, .setup, .hover-card, .path-flyout, .menu-layer") === null;

/** What stands over a list's items and is none of them: its head, whose press orders the list anew, and the name of a group of them, as a date's. */
const heads = ".file-head, .sort-row, .file-group, .grid-group, .inbox-group";

/**
 * Whether a press is on none of the view's items, so what is picked is let go: on its ground, or anywhere on the
 * list's head — a column's name, the button with every order — or on the line that names a group.
 */
export const offItems = (event: SyntheticEvent): boolean =>
  event.target instanceof Element && event.currentTarget.contains(event.target) &&
  (event.target.matches(ground) || event.target.closest(heads) !== null);
