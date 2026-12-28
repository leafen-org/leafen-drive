// What is picked in a list, as every list of the drive picks: a click picks
// one, ⌘ adds or takes away one, ⇧ adds those up to it; a finger holds one and
// goes on with taps (pickingFingers.ts); what leaves the list is no longer picked,
// and isn't as it comes back. The details pane and the path at the foot follow
// what is picked.
import { useCallback, useEffect, useMemo, useRef, useState, type MouseEvent, type SetStateAction } from "react";
import type { DriveFile } from "../api";
import { useDrive } from "../state";
import { staysMarked } from "./listKeyboard";

// What the person just made here (a new folder) is picked once a list shows
// it: its row selected and holding the keyboard. It is the list's of the place
// it was made in or gone to, and of no other: left without it, it is let go.
// Several are picked together, those on the list's next pages as they come,
// until the person picks something there, or lets go: theirs stays.
let madeNext: { ids: string[]; shown: number; where: string } | null = null;
let block: ScrollLogicalPosition = "nearest";
/** The places' lists on the screen: one that already shows the item picks it as it is asked to. */
const shownLists = new Set<() => void>();
/** `where`: the folder's ID, or the place's name, whose list shows it; `center`: an item gone to where it is, shown in the list's middle. */
export const pickWhenListed = (ids: string | string[], where: string, at: ScrollLogicalPosition = "nearest") => {
  madeNext = { ids: [ids].flat(), shown: 0, where };
  block = at;
  for (const look of shownLists) look();
};
/** The items to be picked in the list of a place, till all of them are, so that the list goes on to the pages they are on. */
export const stillToPick = (where: string) => (madeNext?.where === where ? madeNext.ids : null);
/** What a place's list was to pick is let go, that of any place for a list of none: as it is left, rather than looked for in another list, or as the person picks in it. */
export const letGoOfPick = (where?: string) => {
  if (where === undefined || madeNext?.where === where) madeNext = null;
};

/** The items from one to another, whichever comes first. */
function runOf(list: DriveFile[], from: string, to: string): string[] {
  const [a, b] = [from, to].map((id) => list.findIndex((file) => file.id === id));
  return a < 0 || b < 0 ? [to] : list.slice(Math.min(a, b), Math.max(a, b) + 1).map((file) => file.id);
}

/** What is picked as ⇧ takes the keyboard on from an item to another: the run begun at `anchor` ends there instead, and what was picked apart from it stays. */
export function stretched(list: DriveFile[], picked: DriveFile[], anchor: string | null, from: string, to: string): { picked: Set<string>; anchor: string } {
  const start = anchor !== null && list.some((file) => file.id === anchor) ? anchor : from;
  const next = new Set(picked.map((file) => file.id));
  for (const id of runOf(list, start, from)) next.delete(id);
  for (const id of runOf(list, start, to)) next.add(id);
  return { picked: next, anchor: start };
}

/** Picks all of a list: what is read of it at once, and the rest as it comes, unless something else was picked meanwhile. */
export async function pickEvery(list: DriveFile[], all: () => Promise<DriveFile[]>, now: () => { picked: DriveFile[]; setSelected: (ids: Set<string>) => void }): Promise<void> {
  now().setSelected(new Set(list.map((file) => file.id)));
  const whole = await all();
  if (whole.length > list.length && now().picked.length === list.length) now().setSelected(new Set(whole.map((file) => file.id)));
}

export type Picking = ReturnType<typeof usePicking>;

/** What is picked in a list; `where`, the place it lists, for the item to pick that is that place's alone. */
export function usePicking(files: DriveFile[] | null, where?: string) {
  const { setFocused, setPicked } = useDrive();
  const [selected, setNow] = useState<Set<string>>(new Set());
  /** By the person, whom nothing that comes later is picked over. */
  const setSelected = useCallback((next: SetStateAction<Set<string>>) => (letGoOfPick(where), setNow(next)), [where]);
  const [anchor, setAnchor] = useState<string | null>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  const [byFinger, setByFinger] = useState(false);
  // In the order they were picked; a share window puts them in its own (sharing.ts inShareOrder).
  const picked = useMemo(() => {
    const byId = new Map((files ?? []).map((file) => [file.id, file]));
    return [...selected].flatMap((id) => byId.get(id) ?? []);
  }, [files, selected]);
  useEffect(() => (setFocused(picked.length === 1 ? picked[0] : null), setPicked(picked)), [picked, setFocused, setPicked]);
  useEffect(() => () => (setFocused(null), setPicked([])), [setFocused, setPicked]);
  useEffect(() => {
    if (!files) return;
    const listed = new Set(files.map((file) => file.id));
    setNow((now) => ([...now].every((id) => listed.has(id)) ? now : new Set([...now].filter((id) => listed.has(id)))));
  }, [files]);
  const clear = useCallback(() => setSelected(new Set()), [setSelected]);
  /** Let go with the pointer, off the items: none is marked as the keyboard's either. */
  const letGo = useCallback(() => (clear(), setCursor(null)), [clear]);
  /** Another list in its place: nothing is picked in it, nor marked but what the keyboard stays on. */
  const begin = useCallback(() => (setNow(new Set()), setCursor((now) => (staysMarked(now) ? now : null))), []);
  const [sought, setSought] = useState(0);
  useEffect(() => {
    if (where === undefined) return;
    const look = () => setSought((times) => times + 1);
    shownLists.add(look);
    return () => void shownLists.delete(look);
  }, [where]);
  const select = useCallback(
    (file: DriveFile, event: MouseEvent) => {
      const list = files ?? [];
      if (event.shiftKey && selected.size && anchor) {
        // Added to what is picked, from the item last gone to; one picked already is let go alone.
        const next = new Set(selected);
        if (next.has(file.id)) next.delete(file.id);
        else for (const id of runOf(list, cursor ?? anchor, file.id)) next.add(id);
        setSelected(next);
      } else if (event.metaKey || event.ctrlKey) {
        const next = new Set(selected);
        if (next.has(file.id)) next.delete(file.id);
        else next.add(file.id);
        setSelected(next);
      } else setSelected(new Set([file.id]));
      setAnchor(file.id);
      setCursor(file.id);
      setByFinger(false);
    },
    [files, anchor, cursor, selected, setSelected],
  );
  // What a finger began to pick it goes on with, a tap an item, until none is left. One a list picks itself, as what was just made, is
  // no beginning.
  useEffect(() => void (selected.size || setByFinger(false)), [selected]);
  const turn = useCallback((file: DriveFile) => {
    const off = selected.has(file.id);
    setSelected(new Set(off ? [...selected].filter((id) => id !== file.id) : [...selected, file.id]));
    setAnchor(file.id);
    // One taken away is left unmarked: no keyboard goes on from it.
    setCursor(off ? null : file.id);
  }, [selected, setSelected]);
  const hold = useCallback((file: DriveFile) => {
    setSelected((now) => (now.has(file.id) ? now : new Set([...now, file.id])));
    setAnchor(file.id);
    setCursor(file.id);
    setByFinger(true);
  }, [setSelected]);
  const latest = useRef({ picked, setSelected });
  latest.current = { picked, setSelected };
  /** The way to pick all of the list, which a finger has no keys for: the bar has it while one picks. */
  const everyFor = (all: () => Promise<DriveFile[]>) => (byFinger ? () => void pickEvery(files ?? [], all, () => latest.current) : undefined);
  useEffect(() => {
    const next = madeNext && (where === undefined || madeNext.where === where) ? madeNext : null;
    const listed = next ? (files ?? []).filter((file) => next.ids.includes(file.id)).map((file) => file.id) : [];
    if (!next || listed.length <= next.shown) return;
    const first = next.shown === 0, [id] = listed;
    next.shown = listed.length;
    if (listed.length === next.ids.length) madeNext = null;
    setNow(new Set(listed));
    if (!first) return;
    setAnchor(id);
    setCursor(id);
    requestAnimationFrame(() => {
      const row = document.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`);
      row?.focus({ preventScroll: true });
      row?.scrollIntoView({ block });
    });
  }, [files, where, sought]);
  return {
    selected, setSelected, clear, letGo, begin, picked, select, anchor, setAnchor, cursor, setCursor, sought,
    byFinger, goesOn: byFinger || selected.size > 1, turn, hold, everyFor,
  };
}
