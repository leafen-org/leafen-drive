// Workspaces: a card that asks to make the first, and once there are some, a
// button to make another over a card for each — its name, its files, a way to
// see it whole — with the hidden ones folded below. A file on a card is picked
// and opened as in any list, its bar standing where another is made. A
// workspace is seen in a window over the page (WorkspaceWindow.tsx).
import { useEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import { Boxes } from "@leafen/shared-web/boxFault";
import { api, type DriveFile, type Workspace } from "../api";
import { PromptDialog } from "../dialogs/Dialog";
import { useActions } from "../files/actions";
import { moreOf } from "../files/cellSaid";
import { SelectionBar } from "../files/SelectionBar";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { DetailsButton } from "../shell/DetailsButton";
import { itemOfRow, useFingers } from "../shell/fingers";
import { pointOf } from "../shell/pointOf";
import { ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import { shownKind } from "../format";
import { useWorkspaceDeeds } from "./workspaceDeeds";
import { useWorkspacePicking, type WorkspacePicking } from "./workspacePicking";
import { changedWhen, useWorkspaceFileMenu, WorkspaceWindow } from "./WorkspaceWindow";
import { useWorkspaceFiles, useWorkspaces } from "./workspacesShown";
import "./workspaces.css";

/** The page, and the workspace whose window is open over it, named by the address. */
export function Workspaces({ opened = null }: { opened?: string | null }) {
  const { openDialog, notify, refresh } = useDrive();
  const all = useWorkspaces();
  const [showHidden, setShowHidden] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number; /** A file's, not a workspace's. */ file?: boolean } | null>(null);
  const open = (id: string | null) => go(id ? `/drive/workspaces/${id}` : "/drive/workspaces");
  const create = () =>
    openDialog(
      <PromptDialog
        title={t("dialog.newWorkspace")}
        initial={t("workspaces.untitled")}
        action={t("dialog.create")}
        onSubmit={async (name) => {
          const made = await api.createWorkspace(name);
          notify(t("workspaces.created"));
          refresh();
          return () => open(made.id);
        }}
      />,
    );
  const { rename, hide, remove } = useWorkspaceDeeds();
  const menuFor = (workspace: Workspace): MenuItem[] => [
    { label: t("workspaces.renameShort"), onSelect: () => rename(workspace) },
    { label: workspace.hidden ? t("workspaces.show") : t("workspaces.hide"), onSelect: () => hide(workspace) },
    { label: t("workspaces.delete"), onSelect: () => remove(workspace, () => open(null)) },
  ];
  const visible = (all ?? []).filter((workspace) => !workspace.hidden);
  const hidden = (all ?? []).filter((workspace) => workspace.hidden);
  const shown = all?.find((workspace) => workspace.id === opened) ?? null;
  const page = useRef<HTMLDivElement>(null);
  const fileMenuOf = useWorkspaceFileMenu();
  const openFileMenu = (workspace: string, file: DriveFile, x: number, y: number) => setMenu({ items: fileMenuOf(workspace, file), x, y, file: true });
  const { picking, picked, workspace: pickedOf, clear, letGo } = useWorkspacePicking(page, openFileMenu);
  const card = (workspace: Workspace) => (
    <WorkspaceCard key={workspace.id} workspace={workspace} picking={picking} seen={shown?.id === workspace.id} onMenu={(at) => setMenu({ items: menuFor(workspace), ...at })}
      onFileMenu={(file, x, y) => openFileMenu(workspace.id, file, x, y)} onOpen={() => open(workspace.id)} />
  );
  // The bar of the file picked, over the cards of whichever workspace it is in; a file of one deleted meanwhile has none.
  const bar = picked.length > 0 && pickedOf && (
    <div className="workspace-over picked">
      <SelectionBar files={picked} onClear={clear} onMore={(x, y) => openFileMenu(pickedOf, picked[0], x, y)} />
    </div>
  );
  // A press on none of the files lets go of the one picked: on the page's ground, or a card's.
  const off = ({ target, currentTarget }: MouseEvent) =>
    target instanceof Element && currentTarget.contains(target) && !target.closest("[data-id], button, .selection-bar, .scrim, .menu-layer") && letGo();
  return (
    <div className="file-view workspaces" ref={page} tabIndex={-1} onClick={off}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("workspaces.title")}</h1>
          {/* The details beside, and no layout to choose. */}
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
      </ViewTop>
      <ViewList>
        {all === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : (
          <>
            {/* It stands where another is made from, so no card moves under the pointer as a file is picked. */}
            {bar || (visible.length > 0 && (
              <div className="workspace-over">
                <button className="outline-button workspace-make" onClick={create}>
                  {t("workspaces.create")}
                </button>
              </div>
            ))}
            <div className="workspace-cards">
              {visible.length ? visible.map(card) : (
                <div className="workspace-card create">
                  <div className="workspace-art" aria-hidden />
                  <div className="setup-title">{t("workspaces.emptyTitle")}</div>
                  <div className="muted">{t("workspaces.emptyBody")}</div>
                  <button className="outline-button" onClick={create}>
                    {t("workspaces.create")}
                  </button>
                </div>
              )}
            </div>
          </>
        )}
        {/* The hidden ones always have their row, saying so when there are none. */}
        {all !== null && (
          <section className="hidden-workspaces">
            <div className="hidden-workspaces-head">
              <h2>{t("workspaces.hidden")}</h2>
              <button className="icon-button" aria-label={t("workspaces.hiddenToggle")} aria-expanded={showHidden} onClick={() => setShowHidden(!showHidden)}>
                <Icon name={showHidden ? "up" : "down"} />
              </button>
            </div>
            {showHidden && (hidden.length ? (
              <div className="workspace-cards">{hidden.map(card)}</div>
            ) : (
              <div className="hidden-workspaces-none">
                <h3>{t("workspaces.hiddenNone")}</h3>
                <p>{t("workspaces.hiddenNoneBody")}</p>
              </div>
            ))}
          </section>
        )}
      </ViewList>
      <Boxes>
        {shown && (
          <WorkspaceWindow
            workspace={shown} atAddress picking={picking} onClose={() => open(null)}
            onRename={() => rename(shown)} onHide={() => hide(shown)} onDelete={() => remove(shown, () => open(null))}
          />
        )}
      </Boxes>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className={menu.file ? "item-menu" : undefined} />}
    </div>
  );
}

/** How many of its files a card shows. */
const CARD_FILES = 5;

/** A workspace's card: its name and menu, its files each with theirs, picked and opened as a list's, and a way to see it whole. */
function WorkspaceCard({ workspace, picking, seen, onMenu, onFileMenu, onOpen }: {
  workspace: Workspace; picking: WorkspacePicking; /** Whether its window is open, whose files the pick goes by then. */ seen: boolean;
  onMenu: (at: { x: number; y: number }) => void; onFileMenu: (file: DriveFile, x: number, y: number) => void; onOpen: () => void;
}) {
  const actions = useActions();
  const all = useWorkspaceFiles(workspace.id);
  const files = useMemo(() => all?.slice(0, CARD_FILES) ?? null, [all]);
  const { follow } = picking;
  useEffect(() => void (seen || follow(workspace.id, files)), [seen, follow, workspace.id, files]);
  const picked = picking.pickedIn(workspace.id);
  const list = useRef<HTMLDivElement>(null);
  const pickOne = (file: DriveFile) => files && picking.pick(workspace.id, files, file);
  useFingers<DriveFile>(list, { at: (part) => itemOfRow(files, part), tap: (file) => (pickOne(file), actions.open(file), true), hold: pickOne });
  // The keyboard comes to a card at the file picked in it, or its first.
  const stop = files?.some((file) => file.id === picked) ? picked : files?.[0]?.id;
  return (
    <div className="workspace-card">
      <div className="workspace-card-head">
        <span className="grow setup-title">{workspace.name}</span>
        <button className="icon-button small" {...moreOf(workspace.name)} onClick={(event) => onMenu(pointOf(event))}>
          <Icon name="more" size={20} />
        </button>
      </div>
      <div className="workspace-card-files" ref={list} role="grid" tabIndex={-1} aria-label={workspace.name} data-workspace={workspace.id}>
        {files?.length === 0 && <p className="muted">{t("workspaces.noFiles")}</p>}
        {files?.map((file) => {
          const pick = () => pickOne(file);
          return (
            <div
              key={file.id}
              className={`workspace-card-file${file.id === picked ? " selected" : ""}`}
              role="row"
              tabIndex={file.id === stop ? 0 : -1}
              aria-selected={file.id === picked}
              data-id={file.id}
              onFocus={(event) => event.target === event.currentTarget && event.currentTarget.matches(":focus-visible") && picking.stand(workspace.id, files, file)}
              onClick={pick}
              onDoubleClick={() => actions.open(file)}
              onContextMenu={(event) => (event.preventDefault(), pick(), onFileMenu(file, event.clientX, event.clientY))}
            >
              <KindIcon kind={shownKind(file)} color={file.folderColorRgb} />
              <span className="workspace-file-said" role="gridcell">
                <span className="file-name">{file.name}</span>
                <span className="muted">{changedWhen(file.modifiedTime)}</span>
              </span>
              <button className="icon-button small" tabIndex={file.id === stop ? 0 : -1} {...moreOf(file.name)}
                onClick={(event) => (event.stopPropagation(), pick(), (({ x, y }) => onFileMenu(file, x, y))(pointOf(event)))} onDoubleClick={(event) => event.stopPropagation()}>
                <Icon name="more" size={20} />
              </button>
            </div>
          );
        })}
      </div>
      <button className="outline-button workspace-see" onClick={onOpen}>
        {t("workspaces.see")}
      </button>
    </div>
  );
}
