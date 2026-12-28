// What stands over the page — a file's preview — at an entry of its own in the browser's history, the page's address
// staying as it is under it: Back closes it and leaves the page where it was, as Back is how one closes on a phone, and
// Forward opens it again. What covers it goes first: a menu, a window, and in a narrow one a pane or its comments.
import { useEffect, useRef } from "react";

type Entry = { over?: unknown } | null;

/** What the entry the history is at has over its page: its ID, or null. */
const kept = (): string | null => {
  const id = (window.history.state as Entry)?.over;
  return typeof id === "string" ? id : null;
};

/** What is over the page, and the address of the page it is over. */
let now: { id: string; at: string } | null = null;
/** The history is on its way out of the entry of what is over the page no more. */
let leaving = false;
let show: (id: string | null) => void = () => undefined;
let closeCover: () => boolean = () => false;

function write(id: string | null): void {
  const state = { ...(window.history.state as object | null), over: id ?? undefined };
  try {
    if (id !== null && kept() === null) window.history.pushState(state, "");
    else window.history.replaceState(state, "");
  } catch {
    // A browser takes only so many of these at a time, as an arrow held goes through a folder: the one before stays named.
  }
}

/** Out of the entry, or, where the history has nothing before it — a tab opened again as it was —, the entry is the page's own. */
function stepOut(): void {
  if (kept() === null || leaving) return;
  leaving = true;
  window.history.back();
  window.setTimeout(() => leaving && (write(null), left()), 1000);
}

/** Out of it: what was opened meanwhile has its own now. */
function left(): void {
  leaving = false;
  if (now) write(now.id);
}

/** Puts it over the page, at an entry of its own; what is gone on to from it takes its entry, so that one step back leaves them all. */
export function putOver(id: string): void {
  now = { id, at: window.location.href };
  if (!leaving) write(id);
}

/** Takes it away by its own button, and its entry with it: Back goes on from the page as it did before it was opened. */
export function leaveOver(): void {
  if (!now) return;
  now = null;
  stepOut();
}

/** Closes the last of what covers it; false where nothing does. */
function uncover(): boolean {
  if (!document.querySelector(".scrim, .menu-layer")) return closeCover();
  // A menu, a list or a window closes as its Escape closes it: in its own order, and asking first what it asks.
  (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
  return true;
}

window.addEventListener("popstate", (event) => {
  if (leaving && event.isTrusted) return left();
  const id = kept();
  if (id === (now?.id ?? null)) return;
  if (id === null && event.isTrusted && now?.at === window.location.href && uncover()) return window.history.forward();
  now = id === null ? null : { id, at: window.location.href };
  show(id);
});

// The page loaded again, or its address gone to again, shows the page alone.
if ((performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined)?.type !== "back_forward") stepOut();

/** Tells `tell` what the history has over the page as the page comes, and as Back, Forward or another page gone to changes it. */
export function followOver(tell: (id: string | null) => void): () => void {
  show = tell;
  const id = leaving ? null : kept();
  now = id === null ? null : { id, at: window.location.href };
  if (id !== null) tell(id);
  return () => {
    if (show === tell) [now, show] = [null, () => undefined];
  };
}

/** For what stands over the page: closes the last of what covers it, saying whether anything did, before Back closes it. */
export function useCoverClosed(close: () => boolean): void {
  const latest = useRef(close);
  latest.current = close;
  useEffect(() => {
    const mine = () => latest.current();
    closeCover = mine;
    return () => void (closeCover === mine && (closeCover = () => false));
  }, []);
}
