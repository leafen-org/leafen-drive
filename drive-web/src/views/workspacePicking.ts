// What is picked on the workspaces' page: one file at a time, in the workspace
// it was pressed in — a file two of them hold is picked in that one alone —,
// whether its card or its window shows it. The bar over the cards, the details
// pane and the path at the foot follow it as in any list, and the lists' keys
// go through that workspace's files.
import { useCallback, useEffect, useMemo, useState, type KeyboardEvent, type RefObject } from "react";
import type { DriveFile } from "../api";
import { useActions } from "../files/actions";
import { usePicking } from "../files/picking";
import { useListKeys } from "../files/listKeys";
import { setListed } from "../preview/store";
import { useDrive } from "../state";

/** What a card or a window of a workspace does with its files. */
export type WorkspacePicking = {
  /** The file picked in it, null where none is. */
  pickedIn: (workspace: string) => string | null;
  /** Picks one of the files it shows. */
  pick: (workspace: string, files: DriveFile[], file: DriveFile) => void;
  /** The keyboard came to one: the lists' keys go on from it, and nothing is picked by that. */
  stand: (workspace: string, files: DriveFile[], file: DriveFile) => void;
  /** Its files as they are now, where one of them is picked. */
  follow: (workspace: string, files: DriveFile[] | null) => void;
};

/** `page`: the workspaces' page; `openMenu` opens a file's menu, as a file of the workspace it is picked in. */
export function useWorkspacePicking(page: RefObject<HTMLElement | null>, openMenu: (workspace: string, file: DriveFile, x: number, y: number) => void) {
  const { notify, settings } = useDrive();
  const actions = useActions();
  const [list, setList] = useState<{ workspace: string; files: DriveFile[] } | null>(null);
  const { selected, setSelected, clear, letGo, picked, anchor, setAnchor, cursor, setCursor } = usePicking(list?.files ?? null);
  // A preview goes on through the files of the workspace it was opened from.
  useEffect(() => void (list && setListed(list.files)), [list]);
  const workspace = list?.workspace ?? null;
  const go = useCallback((id: string, files: DriveFile[]) => setList((now) => (now?.workspace === id && now.files === files ? now : { workspace: id, files })), []);
  const pick = useCallback((id: string, files: DriveFile[], file: DriveFile) => {
    go(id, files);
    setSelected(new Set([file.id]));
    setAnchor(file.id);
    setCursor(file.id);
  }, [go, setSelected, setAnchor, setCursor]);
  const stand = useCallback((id: string, files: DriveFile[], file: DriveFile) => {
    if (id !== workspace) clear();
    go(id, files);
    setCursor(file.id);
  }, [workspace, clear, go, setCursor]);
  const follow = useCallback((id: string, files: DriveFile[] | null) => setList((now) => (now?.workspace === id && files && now.files !== files ? { workspace: id, files } : now)), []);
  // Where the workspace's files stand, as the lists' keys ask: on the card the keyboard has come to, else the one picked in. A
  // window's keys are its own (windowKeys).
  const area = useMemo(() => ({
    get current() {
      const on = (which: string) => page.current?.querySelector<HTMLDivElement>(`[data-workspace${which}`) ?? null;
      return on("]:focus-within") ?? on(`="${CSS.escape(workspace ?? "")}"]`);
    },
  }), [page, workspace]);
  const files = list?.files ?? null;
  useListKeys({
    files, all: async () => files ?? [], picked, anchor, setAnchor, cursor, setCursor, layout: "list", area, actions,
    // One at a time: of several asked for, the one newly come to.
    setSelected: (ids) => setSelected(ids.size > 1 ? new Set([...ids].filter((id) => !selected.has(id)).slice(0, 1)) : ids),
    folder: null, goUp: null, openMenu: (file, x, y) => workspace && openMenu(workspace, file, x, y), openFolderMenu: null, showCard: () => undefined, sounds: settings.sounds, notify,
  });
  const one = picked[0] ?? null;
  const picking: WorkspacePicking = { pickedIn: (id) => (id === workspace ? one?.id ?? null : null), pick, stand, follow };
  return { picking, picked, workspace, clear, letGo };
}

/** A window's keys on its files, which the page's lists' leave alone: the arrows go to the next and pick it, Enter opens it. */
export function windowKeys(event: KeyboardEvent, files: DriveFile[], at: number, pick: (file: DriveFile) => void, open: (file: DriveFile) => void): void {
  if (event.target !== event.currentTarget || event.metaKey || event.ctrlKey || event.altKey) return;
  const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
  if (event.key !== "Enter" && !by) return;
  event.preventDefault();
  if (!by) return open(files[at]);
  const next = Math.max(0, Math.min(files.length - 1, at + by));
  pick(files[next]);
  (event.currentTarget.parentElement?.querySelectorAll<HTMLElement>("[data-id]")[next])?.focus();
}
