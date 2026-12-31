// What stands over the page at an entry of its own in the browser's history, the page's address staying as it is under
// it: a file's preview, and in a phone's window whatever covers the page — a menu, a window, the search, the places, the
// details. Back closes it and leaves the page where it was, as Back is how one closes on a phone, and Forward opens a
// preview again. What covers a preview goes before it. All that covers the page has one entry: Back closes the last of
// it, and is at that entry again while there is more.
import { useEffect, useRef } from "react";
import { framed } from "../framed";

type Entry = { over?: unknown } | null;

/** The entry of what covers the page, in the place of a preview's ID. */
const COVER = "cover";
/** What covers the page by itself, each closed by Escape; a window with an address of its own is at an entry already. */
const COVERS = ".scrim:not([data-at-address]), .menu-layer, .account-menu, .picks, .expiry, .label-about-card, .label-panel, .ac-filter-editor";
/** How long after the last of them went its entry is kept for the next: a menu's line opens a window, asked for first. */
const NEXT_MS = 1000;
/** Where Back is how one closes: a window as narrow as the details take the page's place in (state.tsx), and a finger's. */
const phone = window.matchMedia("(max-width: 700px), (pointer: coarse)");

/** What the entry the history is at has over its page: a preview's ID, COVER, or null. */
const kept = (): string | null => {
  const id = (window.history.state as Entry)?.over;
  return typeof id === "string" ? id : null;
};

/** What is over the page, and the address of the page it is over. */
let now: { id: string; at: string } | null = null;
/** The history is on its way out of the entry of what is over the page no more. */
let leaving = false;
/** Pages gone on to meanwhile. */
const waiting: (() => void)[] = [];
let show: (id: string | null) => void = () => undefined;
/** What covers the page beside COVERS, the last opened last, each with how it closes. */
const panes: (() => void)[] = [];
let ending = 0;

const covered = (): boolean => panes.length > 0 || document.querySelector(COVERS) !== null;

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

/** Out of it: what was opened meanwhile has its own now, and a page gone on to comes. */
function left(): void {
  leaving = false;
  if (now) write(now.id);
  for (const go of waiting.splice(0)) go();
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

/** Goes on to another page, which takes the entry of what covered this one: Back from it is at this one, and nothing between. One in this one's place (`instead`) has this one's. */
export function goOn(go: (inPlace: boolean) => void, instead: boolean): void {
  if (leaving) return void waiting.push(() => goOn(go, instead));
  if (kept() !== COVER) return go(instead);
  now = null;
  if (!instead) return go(true);
  waiting.push(() => go(true));
  stepOut();
}

/** Closes the last of what covers the page, or the preview. */
function uncover(): void {
  const top = [...document.querySelectorAll(COVERS)].at(-1);
  if (!top) return panes.at(-1)?.();
  // A menu, a list or a window closes as its Escape closes it: in its own order, and asking first what it asks.
  const at = document.activeElement;
  (at && top.contains(at) ? at : top).dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
}

/** Follows whether something covers the page: what comes first is given the entry, and it is let go of a while after the last went. */
function look(): void {
  // Nothing to follow but on a phone, and no search of the page for it at its every change elsewhere.
  if (now?.id !== COVER && (now !== null || !phone.matches || framed)) return window.clearTimeout(ending), void (ending = 0);
  const on = covered();
  if (on && now === null) putOver(COVER);
  if (on || now?.id !== COVER) window.clearTimeout(ending), (ending = 0);
  else ending ||= window.setTimeout(() => ((ending = 0), now?.id === COVER && !covered() && leaveOver()), NEXT_MS);
}

window.addEventListener("popstate", (event) => {
  // This step is none of the person's, and the page is as it was.
  if (leaving && event.isTrusted) return event.stopImmediatePropagation(), left();
  const id = kept();
  if (id === (now?.id ?? null)) return;
  if (id === null && event.isTrusted && now?.at === window.location.href) {
    const cover = now.id === COVER;
    if (covered()) {
      uncover();
      // Of a preview the entry stays while it does; what covered the page alone may have been all there was.
      if (!cover) return window.history.forward();
      return void window.setTimeout(() => (covered() ? window.history.forward() : (now = null)));
    }
    // What had the entry went by itself, and this step was meant to leave the page.
    if (cover) return (now = null), window.history.back();
  }
  now = id === null ? null : { id, at: window.location.href };
  // Gone on to again, an entry with nothing over it any more is gone through.
  if (id === COVER) return look(), window.history.forward();
  show(id);
}, true);

// The page loaded again, or its address gone to again, shows the page alone.
if (kept() === COVER || (performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined)?.type !== "back_forward") stepOut();

new MutationObserver(look).observe(document.body, { childList: true, subtree: true });

/** Tells `tell` what the history has over the page as the page comes, and as Back, Forward or another page gone to changes it. */
export function followOver(tell: (id: string | null) => void): () => void {
  show = tell;
  const id = leaving ? null : kept();
  now = id === null ? null : { id, at: window.location.href };
  if (id !== null && id !== COVER) tell(id);
  return () => {
    if (show === tell) [now, show] = [null, () => undefined];
  };
}

/** For what covers the page, or a preview, and is none of COVERS — a pane in a narrow window: how it closes, null while it doesn't cover it. */
export function useCover(close: (() => void) | null): void {
  const latest = useRef(close);
  latest.current = close;
  const covers = close !== null;
  useEffect(() => {
    if (!covers) return;
    const mine = () => latest.current?.();
    panes.push(mine);
    look();
    return () => {
      panes.splice(panes.indexOf(mine), 1);
      look();
    };
  }, [covers]);
}

/** The same, drawn beside the pane while it covers the page. */
export function Cover({ close }: { close: () => void }): null {
  useCover(close);
  return null;
}
