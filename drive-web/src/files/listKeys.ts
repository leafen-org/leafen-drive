// A list's keys, as the shortcuts dialog lists them: arrows move the pick (⇧
// widens it, ⌘ moves without picking, ⇧Space picks or unpicks), ⌘C/⌘X/⌘V copy,
// cut and paste items, ⇧⌘V pastes shortcuts, and the keys of the item menus act
// on what is picked; the first letters typed find a name.
import { useEffect, useRef, type RefObject } from "react";
import { pressedPastes } from "@leafen/shared-web/pressedPastes";
import { aheadKey, backKey, fromStart, sidesOf, startOf } from "@leafen/shared-web/readingSides";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { mac, typingIn, useListCommands } from "../shell/keys";
import type { Actions } from "./actions";
import { hold, holds, pasted, pastedItems, wordsOf, type Words } from "./clipboard";
import { allCan, canMoveAll, canPutAway } from "./each";
import { brokenOf } from "./shortcuts";
import { guideUrl, openOutside } from "../shell/guide";
import { inList, reach, rowOf, standing, useListKeyboard } from "./listKeyboard";
import { pickEvery, stretched } from "./picking";

export type ListKeys = {
  files: DriveFile[] | null;
  /** The whole list, read to its end. */
  all: () => Promise<DriveFile[]>;
  picked: DriveFile[];
  setSelected: (ids: Set<string>) => void;
  anchor: string | null;
  setAnchor: (id: string | null) => void;
  cursor: string | null;
  setCursor: (id: string | null) => void;
  layout: "list" | "grid";
  area: RefObject<HTMLDivElement | null>;
  actions: Actions;
  /** The folder listed, where pasted items go; none for other lists. */
  folder: DriveFile | null;
  /** Up one folder on the path, when there is one. */
  goUp: (() => void) | null;
  openMenu: (file: DriveFile, x: number, y: number) => void;
  /** What ^⇧A does with the folder listed: the keyboard to its title, whose menu Enter opens. */
  openFolderMenu: ((x: number, y: number) => void) | null;
  showCard: (id: string | null) => void;
  sounds: boolean;
  notify: (text: string, actions?: { label: string; run: () => void }[]) => void;
  /** A list of what was put away (the trash): its items are picked, opened, restored or
   *  deleted for good — Delete deletes them for good — and the keys that change, copy or move items stay out. */
  kept?: boolean;
};

/** The tile straight over or under an item in the grid: the
 *  next row's tile in the same column, or none (the keyboard stays) where that row has none
 *  there — the folders' short tiles and the files' rows alike. One the keyboard can't stand on, as the Activity
 *  page's of an item its person may not open, is passed over. */
function tileAcross(area: HTMLElement | null, id: string, down: boolean): string | null {
  const tiles = [...(area?.querySelectorAll<HTMLElement>(".tile") ?? [])].map((tile) => ({ tile, box: tile.getBoundingClientRect() }));
  const me = tiles.find(({ tile }) => tile.dataset.id === id);
  if (!me) return null;
  const rows = [...new Set(tiles.map(({ box }) => Math.round(box.top)))].sort((a, b) => a - b);
  const step = down ? 1 : -1;
  for (let at = rows.indexOf(Math.round(me.box.top)) + step; at in rows; at += step) {
    const there = tiles.find(({ box }) => Math.round(box.top) === rows[at] && Math.abs(box.left - me.box.left) < box.width / 2)?.tile;
    if (!there) return null;
    if (there.dataset.id) return there.dataset.id;
  }
  return null;
}

/** Where a paste key pressed pastes: the folder listed then, whichever is listed as its paste comes. One for every list of the page, as the next may be drawn by then. */
type Asked = { folder: DriveFile; shortcuts: boolean };
const pastes = pressedPastes<Asked>();

export function useListKeys(keys: ListKeys): void {
  const latest = useRef(keys);
  latest.current = keys;
  const typed = useRef({ text: "", at: 0 });
  useListKeyboard(keys);

  useListCommands((command) => {
    const k = latest.current;
    const target = k.picked[0] ?? k.files?.find((file) => file.id === k.cursor);
    if (command === "up") k.goUp?.();
    // ^A and ⇧F10 open the item's menu where its ⋮ opens it: at the row's end, ending at the ⋮.
    if (command === "more" && target) {
      const row = rowOf(k.area.current, target.id);
      const more = row?.querySelector<HTMLElement>("[aria-haspopup=menu]")?.getBoundingClientRect();
      const box = row?.getBoundingClientRect();
      if (more) k.openMenu(target, fromStart(sidesOf(more).end - 320), more.bottom);
      else k.openMenu(target, fromStart(box ? sidesOf(box).start + 48 : 200), box ? box.bottom : 200);
    }
    if (command === "folderMenu" && k.openFolderMenu) {
      const crumb = document.querySelector<HTMLElement>(".view-title .crumb.current")?.getBoundingClientRect();
      k.openFolderMenu(crumb ? startOf(crumb) : fromStart(280), (crumb?.bottom ?? 120) + 4);
    }
    // ⇧⌘F over a pick lets the pick go, so the filter bar is back in its place for the keyboard.
    if (command === "filters" && k.picked.length) {
      k.setSelected(new Set());
      const toBar = (left: number) => window.requestAnimationFrame(() => {
        const chip = document.querySelector<HTMLElement>(".chip-bar .chip button, .chip-bar button.chip");
        if (chip) chip.focus();
        else if (left) toBar(left - 1);
      });
      toBar(8);
    }
    if (command === "items") {
      const first = target ?? k.files?.[0];
      if (first) (k.setCursor(first.id), k.setAnchor(first.id));
      (first && rowOf(k.area.current, first.id) ? rowOf(k.area.current, first.id) : k.area.current)?.focus();
    }
  });

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const k = latest.current;
      if (typingIn(event.target)) return;
      // A button's own keys press it.
      if ((event.key === "Enter" || event.key === " ") && event.target instanceof Element && event.target.closest("button, a")) return;
      const list = k.files ?? [];
      const command = mac ? event.metaKey : event.ctrlKey;
      const letter = event.code.startsWith("Key") ? event.code.slice(3) : "";
      const picked = k.picked;
      const current = picked.length === 1 ? picked[0] : list.find((file) => file.id === k.cursor) ?? picked[0];
      const act = (run: () => void) => {
        event.preventDefault();
        run();
      };

      // Moving: arrows, a row a step in a list (→ and ← too), a tile or a row of tiles in a grid.
      const grid = k.layout === "grid";
      const steps: Record<string, number> = { ArrowDown: 1, ArrowUp: -1, [aheadKey()]: 1, [backKey()]: -1 };
      const by = steps[event.key];
      if (by && list.length && !event.altKey) {
        event.preventDefault();
        const at = list.findIndex((file) => file.id === (k.cursor ?? picked[picked.length - 1]?.id));
        // With none picked and the keyboard on none, it starts at the one the list has it stand on.
        const start = at < 0 ? list.find((file) => file.id === standing()) : undefined;
        // In a grid, up and down go to the tile in the same column, and stay where there is none.
        const across = grid && at >= 0 && (event.key === "ArrowDown" || event.key === "ArrowUp");
        const over = across ? tileAcross(k.area.current, list[at].id, event.key === "ArrowDown") : null;
        if (across && !over) return;
        const next = start ?? (over ? list.find((file) => file.id === over) ?? list[at] : list[at < 0 ? (by > 0 ? 0 : list.length - 1) : Math.max(0, Math.min(list.length - 1, at + by))]);
        k.setCursor(next.id);
        reach(k.area.current, next.id);
        // Moved without picking, ⇧ goes on from here, what was picked before kept.
        if (command) return k.setAnchor(next.id);
        if (event.shiftKey && picked.length) {
          const run = stretched(list, picked, k.anchor, list[at]?.id ?? next.id, next.id);
          return k.setSelected(run.picked), k.setAnchor(run.anchor);
        }
        k.setSelected(new Set([next.id]));
        return k.setAnchor(next.id);
      }
      if (event.shiftKey && event.code === "Space" && k.cursor) {
        return act(() => {
          const ids = new Set(picked.map((file) => file.id));
          if (ids.has(k.cursor ?? "")) ids.delete(k.cursor ?? "");
          else ids.add(k.cursor ?? "");
          k.setSelected(ids);
          k.setAnchor(k.cursor);
        });
      }
      if (event.altKey && !command && event.key === "ArrowUp") return k.goUp ? act(k.goUp) : undefined;
      if (event.altKey && !command && event.key === aheadKey() && current) return act(() => k.showCard(current.id));
      // On another part of the page (the folder's title, the places) Escape is that part's: what is picked stays.
      if (event.key === "Escape") return inList(k.area.current, event.target) ? k.setSelected(new Set()) : undefined;

      // The item menus' keys, on what is picked.
      if (event.altKey && command && letter) {
        if (k.kept) return;
        if (letter === "E" && current && allCan([current], "canRename")) return act(() => k.actions.rename(current));
        if (letter === "M" && picked.length && canMoveAll(picked) && !picked.some(brokenOf)) return act(() => k.actions.move(picked));
        if (letter === "A" && picked.length) return act(() => k.actions.share(picked));
        if (letter === "S" && picked.length) return act(() => void k.actions.star(picked));
        if (letter === "P" && current) return act(() => k.actions.preview(current, picked));
        return;
      }
      if (event.ctrlKey && event.metaKey && letter === "R" && current && !k.kept) return act(() => k.actions.addShortcut(picked.length ? picked : [current]));
      if (command && !event.shiftKey && !event.altKey && letter === "A") {
        return act(() => {
          // What isn't read yet joins as it comes.
          void pickEvery(list, k.all, () => latest.current);
          // The focus goes to the first item: an arrow after it goes on from there.
          if (list[0]) (k.setCursor(list[0].id), k.setAnchor(list[0].id), reach(k.area.current, list[0].id));
        });
      }
      if (command && event.key === "Enter" && current) return act(() => k.actions.openInNewTab(current));
      // A copy's or a cut's notice leads to how the drive's clipboard works.
      const more = [{ label: t("toast.learnMore"), run: () => openOutside(guideUrl("cut-copy-and-paste")) }];
      // ⌘C and ⌘X put the items' linked names on the clipboard, ⇧⌘C their links with their names as the text.
      if (command && !event.altKey && letter === "C" && picked.length) {
        if (k.kept && !event.shiftKey) return;
        return act(() => {
          hold(picked, false, wordsOf(picked, k.actions.linkOf, false, event.shiftKey));
          k.notify(t("toast.clipCopied", { count: picked.length }), more);
        });
      }
      if (command && !event.shiftKey && !event.altKey && letter === "X" && picked.length && !k.kept && canMoveAll(picked)) {
        return act(() => {
          hold(picked, true, wordsOf(picked, k.actions.linkOf, true, false));
          k.notify(t("toast.clipCut", { count: picked.length }), more);
        });
      }
      // ⌘V pastes what the clipboard holds as the browser's paste brings it (onPaste); where none comes, what was held here.
      if (command && !event.altKey && letter === "V" && k.folder) {
        pastes.press({ folder: k.folder, shortcuts: event.shiftKey }, (asked) => {
          if (!holds()) return false;
          void pasteInto(asked, null);
          return true;
        });
      }
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      // One held since before the list had the keyboard, as that which answered a dialog, opens nothing.
      if (event.key === "Enter" && current) return act(() => event.repeat || k.actions.open(current));
      // ⇧3 by the key's place, whatever it writes on the keyboard at hand.
      const hash = event.key === "#" || (event.shiftKey && event.code === "Digit3");
      if ((event.key === "Delete" || hash) && picked.length && k.kept) return allCan(picked, "canDelete") ? act(() => k.actions.deleteForever(picked)) : undefined;
      if ((event.key === "Delete" || hash) && picked.length && canPutAway(picked, k.folder !== null)) return act(() => k.actions.trash(picked));
      if (event.key === "F2" && current && !k.kept && allCan([current], "canRename")) return act(() => k.actions.rename(current));
      if (event.key.length === 1 && event.key.trim() && list.length) {
        // The first letters typed pick the first item whose name starts with them; one letter pressed again and again goes
        // through those it starts, round to the first. With sounds on, two: one for nothing found, one as the list starts over.
        const now = Date.now();
        const text = (now - typed.current.at < 1000 ? typed.current.text : "") + event.key.toLowerCase();
        typed.current = { text, at: now };
        const same = [...text].every((letter) => letter === text[0]);
        const starting = list.filter((file) => file.name.toLowerCase().startsWith(same ? text[0] : text));
        const turn = same && text.length > 1 && starting.length > 1 ? (text.length - 1) % starting.length : 0;
        const found = same && text.length > 1 && starting.length > 1 ? starting[turn] : list.find((file) => file.name.toLowerCase().startsWith(text));
        if (found) {
          k.setSelected(new Set([found.id]));
          k.setAnchor(found.id);
          k.setCursor(found.id);
          reach(k.area.current, found.id);
          if (k.sounds && same && text.length > 1 && turn === 0) beep(440);
        } else if (k.sounds) beep(220);
      }
    };
    // A paste puts the items the clipboard names in the folder listed: copies, a move for a cut, shortcuts for ⇧⌘V.
    const pasteInto = async ({ folder, shortcuts }: Asked, paste: Words | null) => {
      const { actions } = latest.current;
      const items = await pastedItems(paste);
      if (!items) return;
      if (shortcuts) void actions.pasteShortcuts(items.files, folder);
      else if (items.cut) void actions.moveTo(items.files, folder);
      else void actions.pasteCopies(items.files, folder);
      pasted(items.cut);
    };
    const onPaste = (event: ClipboardEvent) => {
      const press = pastes.came();
      if (typingIn(event.target)) return;
      const { folder, kept } = latest.current;
      const asked = press === "pasted" ? null : press ? press.asked : folder && !kept ? { folder, shortcuts: false } : null;
      if (press || asked) event.preventDefault();
      const data = event.clipboardData;
      if (asked) void pasteInto(asked, data && { html: data.getData("text/html"), text: data.getData("text/plain") });
    };
    window.addEventListener("keydown", onKey);
    window.addEventListener("paste", onPaste);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("paste", onPaste);
    };
  }, []);
}

/** A short sound of the first-letter search, when the person asks for them: lower for nothing found. */
function beep(pitch: number) {
  try {
    const context = new AudioContext();
    const tone = context.createOscillator();
    const level = context.createGain();
    tone.frequency.value = pitch;
    level.gain.value = 0.05;
    tone.connect(level).connect(context.destination);
    tone.start();
    tone.stop(context.currentTime + 0.06);
    tone.onended = () => void context.close();
  } catch {
    // No sound where the browser has none to give.
  }
}
