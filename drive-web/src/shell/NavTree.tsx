// The left side's folders: My Drive and Shared drives open with their arrows to
// the folders in them, and each folder to its own, read as it opens.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { useEffect, useRef, useState, type DragEvent } from "react";
import { api, FOLDER, quoted, type DriveFile } from "../api";
import { knowDrives, shownDrives } from "../drives/drivesShown";
import { useActions } from "../files/actions";
import { droppedFiles } from "../files/dropped";
import { DRAG_TYPE, takesCarried } from "../files/carried";
import { takesFiles } from "../files/FileTable";
import { whyNoFiles } from "../files/noFiles";
import { ListEnd, usePages } from "../files/pages";
import { knowFolders, knownFolders, listedItems } from "../files/shown";
import { t } from "../i18n";
import { Icon, KindIcon, type IconName } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";
import { leaves, useDraggedOff } from "./dragged";

/** What is open in the tree, kept while the app is. */
const opened = new Set<string>();

/** How long something dragged is held over a closed branch before it opens, so that it can be dropped in what is in it. */
const HOLD = 500;

type Branch = { id: string; name: string; path: string; icon: { name: IconName } | { color?: string; shared?: boolean }; inside: "folders" | "drives"; /** The person may add nothing to it. */ shut?: boolean };

/** A branch of the tree: its line, and under it, once it is opened, what is in it. */
export function NavBranch({ branch, depth = 0, current, ends = false }: { branch: Branch; depth?: number; current: boolean; /** The last of its part of the menu, which a gap follows. */ ends?: boolean }) {
  const [open, setOpen] = useState(() => opened.has(branch.id));
  const drop = useDropInto(branch);
  const toggle = (next = !open) => {
    if (next) opened.add(branch.id);
    else opened.delete(branch.id);
    setOpen(next);
  };
  // It stays open whether or not anything is dropped there.
  useEffect(() => {
    if (!drop.held || open) return;
    const wait = window.setTimeout(() => toggle(true), HOLD);
    return () => window.clearTimeout(wait);
  }, [drop.held, open]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <li role="none" className={ends ? "part-end" : undefined}>
      <div className={`nav-item nav-branch${current ? " current" : ""}${drop.over ? " drop-target" : ""}`} style={{ ["--depth" as string]: depth }} {...drop.on}>
        <button className={`nav-arrow${open ? " open" : ""}`} title={t(open ? "nav.collapse" : "nav.expand", { name: fileNameInLine(branch.name) })} aria-hidden tabIndex={-1} onClick={() => toggle()}>
          <Icon name="right" size={12} />
        </button>
        <button
          className="nav-go"
          role="treeitem"
          tabIndex={-1}
          aria-level={depth + 1}
          aria-selected={current}
          aria-current={current ? "page" : undefined}
          aria-expanded={open}
          data-tip={branch.name}
          onClick={() => go(branch.path)}
          onKeyDown={(event) => {
            if ((event.key === aheadKey() && !open) || (event.key === backKey() && open)) {
              event.stopPropagation();
              event.preventDefault();
              toggle(event.key === aheadKey());
            }
          }}
        >
          {"name" in branch.icon ? <Icon name={branch.icon.name} /> : <KindIcon kind="folder" color={branch.icon.color} shared={branch.icon.shared} />}
          <span className="nav-name">{branch.name}</span>
        </button>
      </div>
      {open && <Inside branch={branch} depth={depth + 1} />}
    </li>
  );
}

/**
 * What is dropped on a folder of the tree goes into it: items of a list move there, files of the computer go up. `held` while either
 * is over the branch, `over` where it may be dropped: not on the line of the shared drives, only in one of them, nor a file on a
 * folder that takes none from the person, which still opens to those in it that do.
 */
function useDropInto(branch: Branch) {
  const { fail, uploadFiles, about, settings } = useDrive();
  const actions = useActions();
  const [held, setHeld] = useState<"over" | "past" | false>(false);
  const line = useRef<HTMLDivElement>(null);
  // Given up there (Esc), it may leave without a word.
  useDraggedOff(line, () => setHeld(false), held !== false);
  const takes = branch.inside === "folders";
  const folder = knownFolders.get(branch.id) ?? (branch.id === about.rootFolderId ? ({ id: branch.id, name: branch.name, mimeType: FOLDER } as DriveFile) : undefined);
  const items = (event: DragEvent) => event.dataTransfer.types.includes(DRAG_TYPE);
  const known = (event: DragEvent) => items(event) || (event.dataTransfer.types.includes("Files") && whyNoFiles(settings.organization) === null);
  const goesIn = (event: DragEvent) => takes && known(event) && (items(event) || whyNoFiles(settings.organization, branch.shut) === null);
  return {
    held: held !== false,
    // Items dropped where they can't go are told why; the branch isn't shown as taking them.
    over: held === "over" && (!folder || takesCarried(folder)),
    on: {
      ref: line,
      onDragOver: (event: DragEvent) => {
        if (!known(event)) return;
        if (goesIn(event)) event.preventDefault();
        setHeld(goesIn(event) ? "over" : "past");
      },
      onDragLeave: (event: DragEvent) => leaves(event) && setHeld(false),
      onDrop: (event: DragEvent) => {
        // By itself: dropped as soon as it came, the drag is not followed yet.
        setHeld(false);
        if (!goesIn(event)) return;
        event.preventDefault();
        const ids = event.dataTransfer.getData(DRAG_TYPE);
        if (!ids) return void droppedFiles(event.dataTransfer).then((sent) => uploadFiles(sent, branch.id), fail);
        // As the list they are dragged from shows them, so they leave it at once.
        const dragged = (JSON.parse(ids) as string[]).filter((id) => id !== branch.id), listed = listedItems(dragged);
        Promise.all(dragged.map((id) => listed.get(id) ?? api.get(id)))
          .then((files) => (files.length ? actions.moveTo(files, { id: branch.id, name: branch.name, mimeType: FOLDER }) : undefined))
          .catch(fail);
      },
    },
  };
}

function Inside({ branch, depth }: { branch: Branch; depth: number }) {
  return branch.inside === "drives" ? <DrivesInside depth={depth} /> : <FoldersInside branch={branch} depth={depth} />;
}

const shownDrivesWith = { keep: shownDrives.kept, edits: shownDrives.edits };
const NOT_HIDDEN = "hidden = false";
const readDrives = (token?: string) => api.drives(NOT_HIDDEN, token).then((answer) => ({ items: answer.drives, next: answer.nextPageToken }));
function DrivesInside({ depth }: { depth: number }) {
  const { tick, aside, fail, about } = useDrive();
  const { items, more } = usePages(readDrives, NOT_HIDDEN, `${tick} ${aside}`, fail, shownDrivesWith);
  useEffect(() => void (items && knowDrives(items)), [items]);
  // One hidden leaves the tree at once.
  const branches = items?.filter((drive) => !drive.hidden).map((drive): Branch =>
    ({ id: drive.id, name: drive.name, path: folderPath(drive.id, about.rootFolderId), icon: { name: "sharedDrive" }, inside: "folders", shut: !drive.capabilities.canAddChildren }));
  return <Branches depth={depth} more={more} items={branches} />;
}

function FoldersInside({ branch, depth }: { branch: Branch; depth: number }) {
  const { tick, aside, fail, about } = useDrive();
  const { items, more } = usePages<Branch>(
    (token) =>
      api.list(`${quoted(branch.id)} in parents and mimeType = ${quoted(FOLDER)} and trashed = false`, "name", token).then((answer) => (knowFolders(answer.files), {
        items: answer.files.map((folder) => ({
          id: folder.id, name: folder.name, path: folderPath(folder.id, about.rootFolderId),
          icon: { color: folder.folderColorRgb, shared: folder.shared }, inside: "folders" as const, shut: !takesFiles(folder),
        })),
        next: answer.nextPageToken,
      })),
    branch.id, `${tick} ${aside}`, fail,
  );
  return <Branches depth={depth} more={more} items={items} />;
}

function Branches({ items, more, depth }: { items: Branch[] | null | undefined; more?: () => void; depth: number }) {
  const here = window.location.pathname;
  if (!items?.length) return null;
  return (
    <ul className="nav-list nav-inside" role="group">
      {items.map((inside) => (
        <NavBranch key={inside.id} branch={inside} depth={depth} current={here === inside.path} />
      ))}
      <ListEnd more={more} />
    </ul>
  );
}
