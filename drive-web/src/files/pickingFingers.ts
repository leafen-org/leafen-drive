// The fingers in the lists that pick (picking.ts): a tap opens an item, holding one picks it, and a tap then adds one or takes it away.
import { useEffect, type RefObject } from "react";
import type { DriveFile } from "../api";
import { itemOfRow, useFingers } from "../shell/fingers";
import { isNamedOnly } from "./NamedOnly";
import type { Picking } from "./picking";
import { brokenOf } from "./shortcuts";

/** Whether opening an item does nothing: a folder seen by its name alone, a shortcut that leads nowhere. Its row says why. */
const shut = (file: DriveFile) => isNamedOnly(file) || ["DELETED", "NO_ACCESS"].includes(brokenOf(file) ?? "");

/** The fingers in a list of items to pick from; `open` opens one, null where nothing opens. */
export function usePickingFingers(area: RefObject<HTMLElement | null>, files: DriveFile[] | null, picking: Picking, open: ((file: DriveFile) => void) | null): void {
  useFingers<DriveFile>(area, {
    at: (part) => itemOfRow(files, part),
    tap: (file) => tapped(picking, file, open && !shut(file) ? () => open(file) : null),
    hold: picking.hold,
  });
  usePickingMark(area, picking);
}

/** A tap on an item of a list that picks: it is added or taken away while fingers pick, and else opened, with nothing left picked. */
export function tapped(picking: Picking, file: DriveFile, open: (() => void) | null): boolean {
  if (picking.goesOn || !open) return void picking.turn(file), false;
  picking.letGo();
  open();
  return true;
}

/** While a finger picks, a tap anywhere on an item is one on the item: its buttons step aside (styles-lists.css). */
export function usePickingMark(area: RefObject<HTMLElement | null>, { byFinger }: Picking): void {
  useEffect(() => void area.current?.toggleAttribute("data-picking", byFinger), [area, byFinger]);
}
