// The Activity page: not the drive's whole history but what asks the person's
// attention — requests for access to their items, approvals to give or that
// ended, items shared with them — each with the button that deals with it.
import { DetailsButton } from "../shell/DetailsButton";
import { useFingers } from "../shell/fingers";
import { ViewList, ViewTop } from "../shell/View";
import { leaveFor, openPlace } from "../shell/openPlace";
import { useEffect, useMemo, useRef, useState, type HTMLAttributes, type MouseEvent } from "react";
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { startOf } from "@leafen/shared-web/readingSides";
import { api, type DriveFile, type InboxItem } from "../api";
import { appPlaceOf } from "../files/appPlaces";
import { moreTip } from "../files/cellSaid";
import { gridOf, useFit, type Column } from "../files/columns";
import { PersonCell, placeOf } from "../files/cells";
import { fileMenu } from "../files/fileMenu";
import { Menu, type MenuItem } from "../Menu";
import { formatWhen, shownKind } from "../format";
import { useActions } from "../files/actions";
import { LayoutToggle } from "../files/LayoutToggle";
import { useListKeys } from "../files/listKeys";
import { tapped, usePickingMark } from "../files/pickingFingers";
import { usePicking } from "../files/picking";
import { useSelectBand } from "../files/selectBand";
import { SelectionBar } from "../files/SelectionBar";
import { placeName, useNames } from "../files/names";
import { fileEdits } from "../files/shown";
import { Thumbnail } from "../files/Thumbnail";
import { editorKind } from "../files/editors";
import { ItemMark, NameCell, Named } from "../files/NameCell";
import { ListEnd, usePages } from "../files/pages";
import { sentences, t, type MessageKey } from "../i18n";
import { Icon, rowMarkSize, type IconName } from "../icons";
import { ColumnWords } from "../files/SortArrow";
import { setListed } from "../preview/store";
import { go } from "../router";
import { askedFor, rolesOn } from "../share/roles";
import { useDrive } from "../state";
import { restoredSaid } from "./restoredSaid";
import { useIntoWorkspaces } from "./workspaceDeeds";

/** The groups, each under its mark and name, in this order: Approvals, then Access requests, then the rest. */
const groups: { kinds: InboxItem["kind"][]; title: MessageKey; icon: IconName }[] = [
  { kinds: ["approvalRequest", "signatureRequest", "approvalResult", "signatureResult"], title: "inbox.approvalResults", icon: "person" },
  { kinds: ["accessRequest", "accessDenied"], title: "inbox.accessRequests", icon: "share" },
  { kinds: ["comment"], title: "inbox.comments", icon: "comment" },
  { kinds: ["edit"], title: "inbox.edits", icon: "edit" },
  { kinds: ["templateRequest", "templateResult"], title: "inbox.templates", icon: "file" },
  { kinds: ["letter"], title: "inbox.letters", icon: "mail" },
  { kinds: ["restore"], title: "inbox.restores", icon: "restore" },
  { kinds: ["moved"], title: "inbox.moves", icon: "move" },
  { kinds: ["handedOver"], title: "share.transfer", icon: "people" },
  { kinds: ["share"], title: "inbox.shared", icon: "people" },
];

/**
 * The list's columns past the name: what happened (256, 320 with room), the owner, where — the owner going first as it
 * narrows, then the place; its end always holds the button that deals with an item and its menu.
 */
const columns: Column[] = ["activity", "owner", "location"];
const keep: Column[] = ["activity", "location", "owner"];

/** What a comment is to whoever is told of it; one on an item they are told every comment of comes where the server sends no mail. */
const commentSaid: Record<string, MessageKey> = { assigned: "inbox.commentAssigned", replied: "inbox.commentReplied", commented: "inbox.commented" };
/** The notices that lead to their item alone. */
const opens = new Set<InboxItem["kind"]>(["share", "edit", "letter", "accessDenied", "signatureResult", "restore", "moved", "handedOver"]);
/** The notices whose words are read here: a request's, or an approval's, is read where it is dealt with. */
const worded = new Set<InboxItem["kind"]>(["share", "letter", "accessDenied", "comment"]);
const wordsOf = (item: InboxItem) => item.message && worded.has(item.kind) && <span className="muted inbox-words" data-own-words>{item.message}</span>;
/** Whether a line is about an item the person may not open: one they were refused, or were told of and never let into. */
const shutTo = (item: InboxItem) => item.kind !== "restore" && !item.file.capabilities;
/** What a line is about: its file, with no name where they asked for it and were refused, or a restore, which is of many files and is under
 * its own name and picture. */
const nameOf = (item: InboxItem) => (item.kind === "restore" ? t("rewind.driveTitle") : item.file.name || t("inbox.itemAskedFor"));
/** A line's picture: as large as `size`, else as a row's in every list. */
const markOf = ({ kind, file }: InboxItem, size?: number) => (kind === "restore" ? <Icon name="restore" size={20} /> : <ItemMark file={file} size={size ?? rowMarkSize(shownKind(file))} />);
/** Whether a line is about an item to pick: one there is, that the person may open. */
const pickable = (item: InboxItem) => item.kind !== "restore" && !shutTo(item);

/** What a line is about, named as every list's row names an item (NameCell.tsx); one there is none of to pick by its picture and its words alone. */
const named = (item: InboxItem) => {
  const { file } = item;
  return pickable(item) ? <NameCell file={file} inDrive={Boolean(file.driveId) && file.id !== file.driveId && !appPlaceOf(file)} /> : <Named picture={markOf(item)} name={nameOf(item)} />;
};

/** A group with what is listed under it. */
type Shown = { title: MessageKey; icon: IconName; items: InboxItem[] };
/** How a line stands in its list, a row or a tile: whether it is picked and where the keyboard is, and what a press on it does. */
type Line = HTMLAttributes<HTMLDivElement> & { "data-id"?: string; "data-about"?: string; "data-line": string; onClick: (event: MouseEvent) => void };

export function ActivityPage() {
  const { about, tick, fail, layout, settings, notify, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  const actions = useActions();
  const into = useIntoWorkspaces();
  const office = useServiceAnswers("office");
  const [again, setAgain] = useState(0);
  // The first page holds every request still open, then the newest notices.
  const { items, more } = usePages(
    (token) => api.inbox(token).then((answer) => ({ items: answer.items, next: answer.nextPageToken })),
    "inbox", `${tick} ${again}`, fail,
  );
  const shown = useMemo<Shown[]>(() => groups.flatMap(({ kinds, title, icon }) => {
    const mine = (items ?? []).filter((item) => kinds.includes(item.kind));
    return mine.length ? [{ title, icon, items: mine }] : [];
  }), [items]);
  // What is picked here is an item, as in every list: of two lines about one item the line pressed last is the one it is marked on, else the first.
  const [pressed, setPressed] = useState<Record<string, string>>({});
  const lineOf = useMemo(() => {
    const lines = new Map<string, string>();
    for (const { id, file } of shown.flatMap((group) => group.items.filter(pickable))) if (!lines.has(file.id) || pressed[file.id] === id) lines.set(file.id, id);
    return lines;
  }, [shown, pressed]);
  const files = useMemo(() => items && shown.flatMap((group) => group.items.flatMap(({ id, file }) => (lineOf.get(file.id) === id ? [file] : []))), [items, shown, lineOf]);
  const picking = usePicking(files);
  const { selected, setSelected, clear, letGo, picked, select, anchor, setAnchor, cursor, setCursor } = picking;
  // The preview's arrows go through what is listed.
  useEffect(() => void (files && setListed(files)), [files]);
  // What is done to an item shows on its lines as in every list. They stay where it leaves the others, as for the trash: what it is by then the
  // server says, asked once what was done is.
  useEffect(() => fileEdits.listen((edit) => files && edit(files, "", false) && setAgain((times) => times + 1)), [files]);
  const area = useRef<HTMLDivElement>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const openMenu = (file: DriveFile, x: number, y: number) =>
    setMenu({
      items: fileMenu(selected.has(file.id) ? picked : [file], actions, {
        into,
        elsewhere: true, asksToSign: about.leafenCanRequestSignatures,
        showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
      }),
      x,
      y,
    });
  // Its list takes the keys the others do.
  useListKeys({
    files, all: async () => files ?? [], picked, setSelected, anchor, setAnchor, cursor, setCursor, layout, area, actions,
    folder: null, goUp: null, openMenu, openFolderMenu: null, showCard: () => undefined, sounds: settings.sounds, notify,
  });
  const said = (item: InboxItem) => {
    const who = item.actor.displayName || item.actor.emailAddress;
    switch (item.kind) {
      case "accessRequest":
        return item.for ? t("share.requestForLine", { name: who, whom: item.for, role: rolesOn([{ driveId: item.file.driveId, mimeType: item.file.mimeType ?? "" }]).named(item.role) }) : t(askedFor(item.role), { who });
      case "letter":
        return t("inbox.wrote", { who, subject: item.subject ?? "" });
      case "accessDenied":
        return t("inbox.accessDenied", { who });
      case "approvalRequest":
        return t("inbox.approvalAsked", { who });
      case "approvalResult":
        return t(`approval.status.${item.role}` as MessageKey);
      case "comment":
        return t(commentSaid[item.role] ?? "inbox.commentMentioned", { who });
      case "edit":
        return t("inbox.edited", { who });
      case "signatureRequest":
        return t("inbox.signatureAsked", { who });
      case "signatureResult":
        return t(item.role === "COMPLETED" ? "inbox.signed" : item.role === "DECLINED" ? "inbox.signDeclined" : "inbox.signCanceled");
      case "templateRequest":
        return t("inbox.templateAsked", { who });
      case "restore": {
        const came = item.restored ? restoredSaid(item.restored) : "";
        return item.role ? sentences([t("inbox.restoreStopped"), came]) : came;
      }
      case "moved":
        return t("inbox.movedToDrive", { who });
      case "handedOver":
        return t("inbox.handedOver", { who, whom: item.message });
      case "templateResult":
        return t(item.role === "APPROVED" ? "inbox.templateApproved" : "inbox.templateDeclined");
    }
    // Words are under the name of whoever wrote them.
    return item.role === "owner" ? t("inbox.madeOwner", { who }) : item.message ? t("inbox.sharedBy", { who }) : t("inbox.sharedWithYou");
  };
  // A restore leads to the page that lists the changes, where it can be taken back; any other line's item opens.
  // An item they may not open leads to where they ask for it.
  const open = (item: InboxItem) =>
    item.kind === "restore" ? go("/drive/restore") : shutTo(item) ? go(`/drive/file/d/${item.file.id}/view`) : actions.open(item.file);
  // A finger's tap opens a line's item, and picks it once one is held (fingers.ts).
  const mark = (item: InboxItem) => setPressed((now) => ({ ...now, [item.file.id]: item.id }));
  useFingers<InboxItem>(area, {
    at: (part) => {
      const id = part.closest<HTMLElement>("[data-line]")?.dataset.line;
      return items?.find((item) => item.id === id) ?? null;
    },
    tap: (item) => {
      if (!pickable(item)) return !picking.byFinger && (open(item), true);
      if (picking.goesOn) mark(item);
      return tapped(picking, item.file, () => open(item));
    },
    hold: (item) => pickable(item) && (mark(item), picking.hold(item.file)),
  });
  usePickingMark(area, picking);
  const band = useSelectBand(selected, setSelected, letGo, ({ dataset: { about = "", line = "" } }) => setPressed((now) => ({ ...now, [about]: line })));
  /** The line's item picked alone, as a press on what the line holds picks it. */
  const pickAlone = (item: InboxItem) => {
    if (!pickable(item)) return letGo();
    mark(item);
    setSelected(new Set([item.file.id]));
    setAnchor(item.file.id);
    setCursor(item.file.id);
  };
  const deal = (item: InboxItem) => {
    pickAlone(item);
    if (shutTo(item)) return open(item);
    if (item.kind === "accessRequest") return actions.share(item.file, item.refId ?? "");
    if (item.kind === "signatureRequest") return openPlace(`/drive/file/d/${item.file.id}/sign`);
    if (opens.has(item.kind)) return open(item);
    if (item.kind === "comment") return openPlace(`/drive/file/d/${item.file.id}/view?disco=${encodeURIComponent(item.refId ?? "")}`);
    // A template is answered, and seen, in the gallery of its kind of file.
    // Without the office on the server, the file's own details answer it.
    if ((item.kind === "templateRequest" || item.kind === "templateResult") && office) {
      return leaveFor(`/office/${editorKind(item.file.mimeType) ?? "document"}?ftv=1&tab=organization`);
    }
    setDetailsTab("approvals");
    setDetailsOpen(true);
  };
  // The keyboard comes into the list at one item: the one it was on, a picked one, or the first.
  const stop = files?.some((file) => file.id === cursor) ? cursor : (picked[0] ?? files?.[0])?.id;
  const line = (item: InboxItem, kind: string): Line => {
    const { file } = item;
    const marked = lineOf.get(file.id) === item.id;
    const on = marked && selected.has(file.id);
    return {
      className: `${kind}${on ? " selected" : ""}${marked && !on && cursor === file.id ? " cursor" : ""}`,
      tabIndex: marked && file.id === stop ? 0 : -1,
      "aria-selected": pickable(item) ? on : undefined,
      "data-id": marked ? file.id : undefined,
      "data-about": !marked && pickable(item) ? file.id : undefined,
      "data-line": item.id,
      onClick: (event) => {
        if (!pickable(item)) return letGo();
        mark(item);
        select(file, event);
      },
      onDoubleClick: () => open(item),
      onContextMenu: (event) => {
        if (!pickable(item)) return;
        event.preventDefault();
        if (!selected.has(file.id)) pickAlone(item);
        openMenu(file, event.clientX, event.clientY);
      },
    };
  };
  // The button's word: managing access, signing, opening the comments, opening, or reviewing.
  const dealt = (item: InboxItem) =>
    t(shutTo(item) ? "inbox.open" : item.kind === "accessRequest" ? "inbox.manageAccess" : item.kind === "signatureRequest" ? "inbox.sign" : item.kind === "comment" ? "inbox.openComments" : opens.has(item.kind) ? "inbox.open" : "inbox.review");
  return (
    <div className="file-view" ref={area} tabIndex={-1} {...band.hears}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("nav.activity")}</h1>
          {/* The layout and the details beside, and its refresh a pill under the title. */}
          <div className="view-tools">
            <LayoutToggle />
            <DetailsButton />
          </div>
        </div>
        {picked.length > 0 ? (
          <SelectionBar files={picked} onClear={clear} onAll={picking.everyFor(async () => files ?? [])} onMore={(x, y) => openMenu(picked[0], x, y)} />
        ) : (
          <div className="activity-bar">
            <button className="refresh-pill" onClick={() => setAgain(again + 1)}>
              <Icon name="refresh" size={18} />
              {t("inbox.refresh")}
            </button>
          </div>
        )}
      </ViewTop>
      <ViewList>
        {items === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : items.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("inbox.emptyTitle")}</h2>
            <p>{t("inbox.emptyBody")}</p>
          </div>
        ) : layout === "grid" ? (
          <div className="file-grid" role="grid" aria-label={t("list.items")} aria-multiselectable>
            {shown.map((group) => (
              <div key={group.title} role="rowgroup" className="activity-group">
                <div className="grid-group" role="row">
                  <span role="gridcell"><Icon name={group.icon} size={16} />{t(group.title)}</span>
                </div>
                <div className="tile-row" role="row">
                  {group.items.map((item) => (
                    <div key={item.id} role="gridcell" {...line(item, "tile activity-tile")}>
                      <div className="tile-head">
                        {markOf(item, 20)}
                        <span className="tile-name">{nameOf(item)}</span>
                      </div>
                      <div className="tile-body">
                        {item.kind === "restore" ? <Icon name="restore" size={64} /> : <Thumbnail file={item.file} size={64} />}
                      </div>
                      <div className="activity-said">
                        {said(item)} • {formatWhen(item.time)}
                        {wordsOf(item)}
                      </div>
                      <button className="text-button" onClick={(event) => (event.stopPropagation(), deal(item))}>
                        {dealt(item)}
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            ))}
            <ListEnd more={more} />
          </div>
        ) : (
          <ActivityTable
            shown={shown}
            line={line}
            said={said}
            deal={deal}
            dealt={dealt}
            more={more}
            onMenu={(item, x, y) => {
              if (!selected.has(item.file.id)) pickAlone(item);
              openMenu(item.file, x, y);
            }}
          />
        )}
        {band.box}
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}

/** The list of what asks attention, its columns fitted to its width. */
function ActivityTable({ shown, line, said, deal, dealt, more, onMenu }: {
  shown: Shown[]; line: (item: InboxItem, kind: string) => Line; said: (item: InboxItem) => string; deal: (item: InboxItem) => void; dealt: (item: InboxItem) => string;
  more: Parameters<typeof ListEnd>[0]["more"]; onMenu: (item: InboxItem, x: number, y: number) => void;
}) {
  const { about, layout } = useDrive();
  const box = useRef<HTMLDivElement>(null);
  const fit = useFit(box, columns, "activity", layout, keep);
  const heads: Record<string, MessageKey> = { activity: "nav.activity", owner: "column.owner", location: "column.location" };
  const files = useMemo(() => shown.flatMap((group) => group.items.map((item) => item.file)), [shown]);
  const names = useNames(files, about.rootFolderId);
  // An item the person can't open, as one whose request was turned down, is in no place of theirs: the drive tells its name alone.
  const place = (file: DriveFile): { icon: IconName; name: string } | null =>
    file.driveId && file.id === file.driveId ? { icon: "sharedDrive", name: t("nav.sharedDrives") }
      : !file.capabilities ? null : { icon: placeOf(file, about.rootFolderId), name: placeName(file, names, about.rootFolderId) };
  return (
    <div className="file-table activity-table" role="grid" aria-label={t("list.items")} aria-multiselectable ref={box} style={{ ["--grid" as string]: gridOf(fit) }}>
      <div className="file-row file-head" role="row">
        <span className="cell name" role="columnheader"><ColumnWords>{t("column.name")}</ColumnWords></span>
        {fit.columns.map((column) => <span key={column} className={`cell col-${column}`} role="columnheader"><ColumnWords>{t(heads[column])}</ColumnWords></span>)}
        <span />
      </div>
      {shown.map((group) => (
        <div key={group.title} role="rowgroup">
          <div className="inbox-group"><Icon name={group.icon} size={16} />{t(group.title)}</div>
          {group.items.map((item) => {
            const owner = item.file.owners?.[0];
            const where = place(item.file);
            return (
              <div key={item.id} role="row" {...line(item, "file-row")}>
                {named(item)}
                {fit.columns.map((column) =>
                  column === "activity" ? (
                    <span key={column} className="cell col-activity inbox-said" role="gridcell">
                      <span>{said(item)} • {formatWhen(item.time)}</span>
                      {wordsOf(item)}
                    </span>
                  ) : column === "owner" ? (
                    <span key={column} className="cell col-owner" role="gridcell"><PersonCell person={owner} name={owner?.me ? t("owner.me") : owner?.displayName || owner?.emailAddress || ""} /></span>
                  ) : (
                    <span key={column} className="cell col-location" role="gridcell">{where?.name && <><Icon name={where.icon} size={18} /> <span className="file-name">{where.name}</span></>}</span>
                  ),
                )}
                <span className="cell inbox-actions" role="gridcell">
                  <button className="text-button inbox-deal" onClick={(event) => (event.stopPropagation(), deal(item))}>{dealt(item)}</button>
                  <button className="icon-button small" aria-label={moreTip()} aria-description={nameOf(item)} data-tip={moreTip()} data-tip-place="above" aria-haspopup="menu"
                    // A restore is of no one item to act on, and one that is shut lets nothing be done: the button's place stays empty.
                    style={item.kind === "restore" || shutTo(item) ? { visibility: "hidden" } : undefined}
                    onClick={(event) => {
                      event.stopPropagation();
                      // Hung from the button's foot at its left, to the right where there is room, as every row's menu.
                      const at = event.currentTarget.getBoundingClientRect();
                      onMenu(item, startOf(at), at.bottom);
                    }}>
                    <Icon name="more" size={20} />
                  </button>
                </span>
                {/* Too narrow for a column of what happened, the list says it under the item's name. */}
                {!fit.columns.includes("activity") && (
                  <span className="cell inbox-said inbox-under" role="gridcell"><span>{said(item)} • {formatWhen(item.time)}</span>{wordsOf(item)}</span>
                )}
              </div>
            );
          })}
        </div>
      ))}
      <ListEnd more={more} />
    </div>
  );
}
