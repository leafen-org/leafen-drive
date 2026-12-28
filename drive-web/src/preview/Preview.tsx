// A file previewed: over the page, with the items beside it in the list to
// go on to, or alone at its own address (/drive/file/d/<ID>/view). Its kind
// decides how it is drawn and which tools it has; the comments on it stand
// beside it, each at its part.
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { backKey } from "@leafen/shared-web/readingSides";
import { api, ApiError, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { useApprovalBand } from "../files/approvalBand";
import { appPlaceOf, useAppPlaces } from "../files/appPlaces";
import { canMoveAll } from "../files/each";
import { sawFile } from "../files/opened";
import { Details } from "../files/Details";
import { LabelPanel } from "../labels/LabelSection";
import { openedAs, openEditor, useEditor } from "../files/editors";
import { RestrictionsPane } from "../files/RestrictionsPane";
import { riskOf } from "../files/risky";
import { t } from "../i18n";
import { Icon } from "../icons";
import { OutsideMark } from "../share/OutsideMark";
import { useQuickShare } from "../share/quickShare";
import { AccountMenu } from "../shell/AccountMenu";
import { useKeyboardHeld } from "../shell/keyboardPlace";
import { isHere, offlineNow } from "../offline/offline";
import { mac } from "../shell/keys";
import { AppPill } from "./AppPill";
import { decidingApp, saidOf, type DecidingApp } from "../refusals";
import { detailsCover, useDrive } from "../state";
import { AccessNeeded } from "../views/AccessNeeded";
import { ArchiveView } from "./ArchiveView";
import { CommentCards, SIDE } from "./CommentCards";
import { CommentNotices } from "./CommentDialogs";
import { CommentSheet } from "./CommentSheet";
import { FindBar } from "./FindBar";
import { askedTime, isFilmPart, useFilmSide, type FilmPart } from "./FilmSide";
import { Head, Split, ToolRow, type HeadMenu } from "./Head";
import { ImageView } from "./ImageView";
import { barOf, drawnByOffice, fillsStage, findStarts, fitOf, frameOf, gutterOf, nextZoom, paged, seenAs, seenTools, startsFitted, thumbsFit, THUMBS_WIDTH, toolsOf, useShownAs, type Shown } from "./kinds";
import { MediaView, playKey } from "./MediaView";
import { inOwnersTrash, NoPreview } from "./NoPreview";
import { previewMenus } from "./menus";
import { Notes, useHeld } from "./Notes";
import { OfficeView } from "./OfficeView";
import { useOpenWith } from "./openers";
import type { PdfDocument } from "./pdf";
import { PdfThumbs, PdfView } from "./PdfView";
import { PreviewShortcuts } from "./PreviewShortcuts";
import { SignTool, useSigning } from "../signing/useSigning";
import { usePrinting } from "./usePrinting";
import { useSwipe } from "./useSwipe";
import { useCoverClosed } from "./overPage";
import { useHadFile } from "./store";
import { onlySeen } from "./seen";
import { TextView } from "./TextView";
import { useCommenting } from "./useCommenting";
import { Waiting } from "./Waiting";
import { useShownAgain, useTriedAgain } from "./reached";
import { failureOf, type Failure } from "./viewer";
import { usePages } from "./usePages";
import "./styles";
import { namePlaceTab } from "../shell/tabTitle";
import { fileEdits, gone } from "../files/shown";

export type PreviewProps = {
  id: string;
  /** Closes the preview over the page; none for one at its own address. */
  onClose?: () => void;
  previous?: (() => void) | null;
  next?: (() => void) | null;
  /** The approval it is opened at, shown beside it. */
  approval?: string; /** Gone on to from the item beside it: a film or a sound waits to be played. */ stepped?: boolean;
  /** Who is signed in, whose account card the picture at the corner opens; for one at its own address. */
  session?: Session;
};

export function Preview({ id, onClose, previous, next, approval = "", stepped = false, session }: PreviewProps) {
  const { fail, notify, openDialog, dialog, tick, lost, setDetailsPart } = useDrive();
  const actions = useActions();
  // As the page has it from the first frame, where it has it, while it is read again (store.ts).
  const [file, setFile] = useHadFile(id);
  const [missing, setMissing] = useState<boolean | "gone" | DecidingApp>(false);
  const [failed, setFailed] = useState<Failure | null>(null);
  // The server can't be reached and the file isn't on this device: it shows once it can.
  const unreached = () => (offlineNow().away && !isHere(id) ? { message: t("preview.away"), shut: true, away: true as const } : null);
  const again = useTriedAgain(id, failed, file?.id === id), shownAgain = useShownAgain();
  const shows = useRef({ id: file?.id, waits: false });
  shows.current = { id: file?.id, waits: failed?.away === true };
  const [natural, setNatural] = useState<{ width: number; height: number } | null>(null);
  const [zoom, setZoom] = useState(100);
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [[thumbsAsked, setThumbs], [paneAway, setPaneAway]] = [useState<boolean | null>(null), useState(false)];
  const [written, setWritten] = useState(false);
  const [side, setSide] = useState<"details" | "approvals" | "labels" | "limits" | FilmPart | null>(null);
  const [find, setFind] = useState(false);
  const [findAsk, setFindAsk] = useState<{ by: 1 | -1; times: number }>({ by: 1, times: 0 });
  const [openMenu, setOpenMenu] = useState<HeadMenu | null>(null);
  const [headHidden, setHeadHidden] = useState(false);
  const [full, setFull] = useState(false);
  const [drawn, setDrawn] = useState(0);
  const [room, setRoom] = useState({ stage: 1024, width: 800, height: 500 });
  const root = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const doc = useRef<HTMLDivElement>(null);
  const seen = onlySeen(file);
  const as = useShownAs(file), shown: Shown = seen ? seenAs(as) : as;
  // What its owner put in their trash, the others it is shared with see nothing of: a card, full screen alone.
  const broken = failed !== null || missing !== false || (file !== null && shown === "none") || inOwnersTrash(file);
  // A workbook its viewer may not take is laid out as one they may: a sheet at its own size over the sheets' tabs.
  const sheeted = Boolean(pdf?.sheets?.length);
  const laid: Shown = sheeted ? "sheet" : shown;
  // A picture within half its frame each way has nothing to zoom: it comes without the tools.
  const little = shown === "image" && (!natural || (natural.width <= (room.width - 16) / 2 && natural.height <= room.height / 2));
  const { onHeld, said: heldSaid, less } = useHeld(file?.id);
  const tools = broken ? toolsOf("none") : less({ ...(seen ? seenTools : toolsOf)(shown), ...(sheeted ? { pages: false, print: false, select: null } : {}), ...(little ? { zoom: null } : {}) });
  // An editor takes the whole file, which one who may only see it doesn't get.
  const editing = file && !seen ? openedAs(file.mimeType) : null;
  const editors = useEditor(editing);
  const risk = file ? riskOf(file) : null;
  const mayDownload = file?.capabilities?.canDownload !== false;
  const { pages, goPage } = usePages({ doc, stage, drawn, on: tools.pages, count: pdf?.numPages, id });
  const talk = useCommenting({ id, file, doc, select: tools.select, pages: pages?.count ?? 1, pdf, drawn, zoom, room, off: broken, timed: shown === "video" });
  const frame = { width: frameOf(room.width, talk.beside ? SIDE : 0), height: room.height };
  useSwipe(stage, shown === "image" && zoom <= 100 && !broken && !talk.picking, previous, next);
  const thumbs = Boolean(pdf) && !broken && !sheeted && !paneAway && (thumbsAsked ?? thumbsFit(room.width, talk.beside ? SIDE : 0));
  const signs = useSigning({ file, pdf: shown === "pdf" && !broken, doc, at: pages?.at ?? 0, alone: !onClose, redrawn: [drawn, zoom, room, talk.beside, side] });

  useEffect(() => {
    let live = true;
    api.get(id).then(
      (found) => {
        if (!live) return;
        if (shows.current.id !== id || shows.current.waits) setFailed(null);
        setFile(found);
        // An editor's head opens the file here with one of its dialogs up, and a notice with its comment.
        const asked = new URLSearchParams(window.location.search);
        if (!onClose && (asked.has("dialog") || asked.has("disco"))) {
          window.history.replaceState(window.history.state, "", window.location.pathname);
          const wanted = asked.get("dialog");
          if (wanted === "share") actions.share(found);
          else if (wanted === "move") actions.move([found]);
          else if (wanted === "versions") actions.versions(found);
          if (asked.get("disco")) (talk.setActive(asked.get("disco")), talk.setShown("all"));
        }
      },
      (error: unknown) => {
        if (!live) return;
        // Gone for good, or out of the person's reach, while the list still showed it: the lists let it go as the preview says so.
        if (error instanceof ApiError && (error.status === 404 || error.status === 403)) {
          // What shows is this item, as far as it was known, never the one shown before it — nor its name once items went from reach.
          setFile((now) => (now?.id === id && !lost ? now : null));
          setMissing(error.gone ? "gone" : decidingApp(error) ?? true);
          fileEdits.show(gone([id]));
        } else if (shows.current.id === id && !shows.current.waits) fail(error);
        // Nothing of it shows yet: it is said where it would, not waited for.
        else setFailed(unreached() ?? { message: saidOf(error), ...failureOf(error), shut: true });
      },
    );
    return () => void (live = false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, fail, tick, lost, again, shownAgain]);
  // Another item starts as it opens, at its own size.
  useEffect(() => {
    setFailed(null);
    setZoom(100);
    setNatural(null);
    setWritten(false);
    setFind(false);
    setMissing(false);
    stage.current?.scrollTo(0, 0);
    // The keyboard starts on what is shown, so Space and the arrows move through it.
    (stage.current ?? root.current)?.focus({ preventScroll: true });
  }, [id]);
  useEffect(() => setFailed(null), [file?.headRevisionId]);
  useEffect(() => void (file && !onClose && namePlaceTab(file.name)), [file, onClose]);
  // Someone who opened it to see it has seen it.
  // An app's file is in no list of what was opened, and is shared by the app.
  useAppPlaces();
  const app = file ? appPlaceOf(file) : undefined;
  useEffect(() => void (file?.id && !app && sawFile(file.id)), [file?.id]);
  // The keyboard stays in the preview while it covers the page.
  useKeyboardHeld(() => !document.querySelector(".scrim, .menu-layer") && (stage.current ?? root.current)?.focus({ preventScroll: true }));
  useEffect(() => {
    const follow = () => setFull(document.fullscreenElement !== null);
    document.addEventListener("fullscreenchange", follow);
    return () => document.removeEventListener("fullscreenchange", follow);
  }, []);
  useLayoutEffect(() => {
    const box = stage.current;
    if (!box) return;
    const read = () => setRoom({ stage: box.offsetWidth, width: Math.max(200, box.clientWidth - gutterOf(laid)), height: Math.max(150, box.clientHeight - 80) });
    read();
    const watch = new ResizeObserver(read);
    watch.observe(box);
    return () => watch.disconnect();
  }, [file === null, laid]);

  const onDrawn = useCallback(() => setDrawn((times) => times + 1), []);
  const onFailed = useCallback((failure?: Failure) => setFailed(unreached() ?? failure ?? {}), [id]); // eslint-disable-line react-hooks/exhaustive-deps
  // Pages drawn later than the rest move what stands on them.
  useEffect(() => {
    const box = doc.current;
    if (!box) return;
    let waiting = 0;
    const again = () => {
      window.cancelAnimationFrame(waiting);
      waiting = window.requestAnimationFrame(onDrawn);
    };
    const watch = new ResizeObserver(again);
    watch.observe(box);
    box.addEventListener("drawn", again, true);
    return () => {
      window.cancelAnimationFrame(waiting);
      watch.disconnect();
      box.removeEventListener("drawn", again, true);
    };
  }, [onDrawn, id]);

  // ---- what its menus and keys do ----
  const stepZoom = useCallback((by: 1 | -1) => setZoom((now) => nextZoom(now, by, shown === "image")), [shown]);
  const fitAt = useRef(0); // the size the page was last fitted at: its button says Fit while it still is; the stage as it is now
  const fitZoom = () => setZoom((fitAt.current = fitOf(stage.current ? Math.max(200, stage.current.clientWidth - gutterOf(laid)) : room.width)));
  // Where a page is wider than the window, it starts as wide as the window (kinds.ts). What the server
  // draws of an office file is pages or a workbook's sheets, known once it is read.
  const tight = !(seen && shown === "pdf" && !pdf) && startsFitted(laid, tools, room.stage, room.width);
  useEffect(() => {
    if (tight) fitZoom();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, tight]);
  const fullScreen = () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.());
  const download = () => file && mayDownload && void actions.download([file]);
  const [print, printing] = usePrinting(mayDownload && tools.print === true ? file : null, shown, fail);
  const openAlone = () => file && window.open(`/drive/file/d/${file.id}/view`, "_blank", "noopener");
  const showDetails = () => setSide((now) => (now === "details" ? null : "details"));
  // The file menu's approvals open the pane at them; its security limitations have a pane of their own.
  const showApprovals = () => {
    setDetailsPart(null);
    setSide("approvals");
  };
  const known = file?.id === id;
  const approvals = useApprovalBand({ file: known ? file : null, given: approval, open: side === "approvals", onOpen: showApprovals });
  useEffect(() => {
    if (approval && known) showApprovals();
  }, [approval, known]); // eslint-disable-line react-hooks/exhaustive-deps
  const quick = useQuickShare(file);
  const film = useFilmSide({ file, on: shown === "video" && !broken, part: side, onPart: setSide, say: notify, link: () => (file ? actions.linkOf(file) : "") });
  const beside = isFilmPart(side) && !film.pane ? null : side;
  const opener = useOpenWith({ file, seen, alone: !onClose, editor: Boolean(editing && editors), actions, openAlone });
  const menus = file
    ? previewMenus(file, {
        shown, broken, tools, zoom, openItems: opener.items, mayDownload, talk, actions, download, print, stepZoom, fullScreen,
        thumbnails: pdf && !sheeted ? { label: t("preview.thumbnails"), checked: thumbs, onSelect: () => setThumbs(!thumbs) } : null,
        film: film.items, details: showDetails, approvals: showApprovals, limits: () => setSide("limits"),
        sign: signs.offer,
        labels: () => setSide("labels"),
        resetZoom: () => setZoom(100),
        find: () => setFind(true),
        notices: () => openDialog(<CommentNotices file={file} />),
        shortcuts: () => openDialog(<PreviewShortcuts />),
      })
    : [];

  // What Back closes before the preview, where it covers the file: a pane has the whole of a narrow window.
  useCoverClosed(() => {
    const covering = !detailsCover() ? null : signs.leave ?? (side ? () => setSide(null) : null);
    const close = covering ?? (talk.picking ? () => talk.setPicking(false) : talk.up ? talk.putAway : null);
    close?.();
    return close !== null;
  });

  const keys = (event: KeyboardEvent) => {
    if (dialog || document.querySelector(".scrim, .menu-layer")) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    const command = mac ? event.metaKey : event.ctrlKey;
    if (!(command && event.code === "KeyP") && target?.closest("input:not([type=range]), textarea, select, [contenteditable]")) return;
    const act = (run: () => void) => {
      event.preventDefault();
      event.stopImmediatePropagation();
      run();
    };
    if (event.ctrlKey && event.altKey) {
      const menu = ({ KeyF: "file", KeyV: "view", KeyI: "insert", KeyT: "tools", KeyH: "help" } as Record<string, HeadMenu>)[event.code];
      if (menu && menus.some(([name]) => name === menu)) act(() => setOpenMenu(menu));
      return;
    }
    // ⌘ with ⌥ is another key: ⌥⌘P over a preview prints nothing.
    if (command && event.altKey) return;
    if (command) {
      if (event.code === "KeyD") act(() => download());
      else if (event.code === "KeyP" && tools.print) act(() => print());
      else if (event.code === "KeyF" && tools.find) act(() => setFind(true));
      else if (event.code === "KeyG" && tools.find) act(() => (find ? setFindAsk((was) => ({ by: event.shiftKey ? -1 : 1, times: was.times + 1 })) : setFind(true)));
      else if (event.code === "Slash") act(() => openDialog(<PreviewShortcuts />));
      return;
    }
    if (event.altKey) return;
    if ((shown === "video" || shown === "audio") && playKey(event)) return act(() => undefined);
    switch (event.key) {
      case "Escape":
        if (talk.escaped()) return act(() => undefined);
        if (find) return act(() => setFind(false));
        if (talk.active || talk.up) return act(talk.putAway);
        // A side pane open goes first: the next Escape closes the preview.
        if (side) return act(() => setSide(null));
        if (onClose) act(onClose);
        return;
      case "ArrowLeft":
      case "ArrowRight": {
        const step = event.key === backKey() ? previous : next;
        // A slider's arrows are its own.
        return step && !event.shiftKey && !target?.matches("input") ? act(step) : undefined;
      }
      case "+":
      case "=":
        if (tools.zoom) act(() => stepZoom(1));
        return;
      case "-":
        if (tools.zoom) act(() => stepZoom(-1));
        return;
    }
    if (event.shiftKey) return;
    if (event.code === "KeyS" && file && !file.trashed) act(() => void actions.star([file], true));
    // D opens the details, and asked again leaves them open.
    else if (event.code === "KeyD") act(() => setSide("details"));
    // O opens the file in what it opens with, a new tab; a sound has none, and O does nothing.
    else if (event.code === "KeyO" && file) act(() => (editing && editors ? openEditor(file) : onClose && shown !== "audio" ? openAlone() : undefined));
    else if (pages && event.code === "KeyJ") act(() => goPage(Math.min(pages.count - 1, pages.at + 1)));
    else if (pages && event.code === "KeyK") act(() => goPage(Math.max(0, pages.at - 1)));
  };
  const latestKeys = useRef(keys);
  latestKeys.current = keys;
  useEffect(() => {
    const listen = (event: KeyboardEvent) => latestKeys.current(event);
    window.addEventListener("keydown", listen, true);
    return () => window.removeEventListener("keydown", listen, true);
  }, []);

  if (missing && !onClose) return <AccessNeeded id={id} gone={missing === "gone" ? "file" : undefined} app={typeof missing === "object" ? missing : undefined} />;
  const cards = file && {
    fileId: file.id, foot: talk.timed, mayComment: talk.allowed, comments: talk.visible, standing: talk.standing, tops: talk.tops, active: talk.active, onActive: talk.setActive,
    draft: talk.draftCard, onDraft: talk.onDraft, onDraftEnd: talk.endDraft, held: talk.held, change: talk.change, onReply: talk.onReply,
  };
  const viewer = { file: file as DriveFile, zoom, onDrawn, onFailed, onHeld };
  // What stands beside the document keeps its room: the comments after it, the pages small before it.
  const sides = {
    ["--side" as string]: talk.beside ? `${SIDE}px` : "0px", ["--start" as string]: thumbs ? `${THUMBS_WIDTH}px` : "0px", ["--bar" as string]: `${barOf(room, natural, frame, zoom)}px`,
  };
  return (
    <div
      className={`preview${onClose ? "" : " alone"}${headHidden || full ? " bare" : ""}${full ? " full" : ""}${beside || signs.panel ? " with-details" : ""}${talk.picking ? ` commenting${tools.select === "area" ? " by-area" : ""}` : ""}`}
      role="dialog"
      aria-modal={onClose ? true : undefined}
      aria-label={file?.name ?? t("app.loading")}
      tabIndex={-1}
      ref={root}
    >
      {signs.band ?? approvals.band}
      <Head
        file={file}
        menus={menus}
        openMenu={openMenu}
        setOpenMenu={setOpenMenu}
        onClose={onClose}
        mark={quick.outside && <OutsideMark />}
        onRename={() => file && actions.rename(file)}
        onLabels={() => setSide("labels")}
        onMove={file && !file.trashed && canMoveAll([file]) ? () => actions.move([file]) : undefined}
        onShortcut={file && !file.trashed && !app ? () => actions.addShortcut([file]) : undefined}
        opener={
          file && (
            <>
              {signs.save}
              {opener.button}
            </>
          )
        }
      >
        {app && <AppPill place={app} />}
        {file && !file.trashed && !app && (
          <Split
            primary
            label={t("menu.share")}
            icon={<Icon name={quick.alone ? "lock" : "people"} size={18} />}
            sign={<Icon name="share" size={20} />}
            items={quick.items}
            moreLabel={t("preview.quickShare")}
            dot={quick.waiting ? t("share.requests") : undefined}
            onClick={() => actions.share(file)}
          />
        )}
        {!onClose && session && <AccountMenu session={session} />}
      </Head>
      <ToolRow
        tools={tools}
        zoom={zoom}
        setZoom={setZoom}
        stepZoom={stepZoom}
        fitZoom={fitZoom} fitted={tight && zoom === fitAt.current}
        pages={pages}
        onGo={goPage}
        onDownload={download}
        mayDownload={mayDownload} trashed={file?.trashed === true}
        onPrint={print}
        onFull={fullScreen}
        onDetails={showDetails}
        onComment={talk.allowed ? talk.start : undefined} commentKinds={talk.kinds} comments={talk.under}
        film={film.tools} more={<SignTool offer={signs.offer} />} moreItems={[...film.items, ...(signs.offer && typeof signs.offer === "object" ? [signs.offer] : [])]}
        commenting={talk.picking || talk.draft !== null}
        onHide={onClose ? undefined : () => setHeadHidden(!headHidden)}
        hidden={headHidden}
        mode={
          shown === "markdown" && !broken ? (
            <span className="pv-mode" role="group">
              <button aria-pressed={written} className={written ? "on" : ""} aria-label={t("preview.markdown")} title={t("preview.markdown")} onClick={() => setWritten(true)}>
                <Icon name="code" size={18} />
              </button>
              <button aria-pressed={!written} className={written ? "" : "on"} aria-label={t("menu.preview")} title={t("menu.preview")} onClick={() => setWritten(false)}>
                <Icon name="eye" size={18} />
              </button>
            </span>
          ) : undefined
        }
      />
      <Notes risk={risk} held={heldSaid} />
      {talk.picking && (
        <div className="pv-hint" role="status">
          {t(tools.select === "area" ? "comment.pickArea" : "comment.pickText")}
          <button className="icon-button small" aria-label={t("preview.close")} onClick={() => talk.setPicking(false)}>
            <Icon name="close" size={18} />
          </button>
        </div>
      )}
      {find && tools.find && <FindBar doc={() => doc.current} pdf={pdf} drawn={drawn} starts={findStarts(shown)} ask={findAsk} onClose={() => setFind(false)} />}
      <div className="pv-body">
        {pdf && !broken && !sheeted && <PdfThumbs pdf={pdf} at={pages?.at ?? 0} onGo={goPage} shown={thumbs} onShow={setThumbs} pane={!paneAway} onPane={(on) => setPaneAway(!on)} />}
        <div
          className={`pv-stage${paged(laid) ? " paged" : ""}${fillsStage(laid) && !broken ? " filled" : ""}${zoom > 100 && shown === "image" ? " movable" : ""}`}
          ref={stage}
          tabIndex={-1} role="region" aria-label={file ? t("preview.showing", { name: file.name }) : t("app.loading")}
          onPointerUp={talk.onSelected}
          onMouseDown={(event) => {
            const at = event.target as HTMLElement;
            const onBar = at === stage.current && event.nativeEvent.offsetX > at.clientWidth;
            if (event.button !== 0 || onBar || at.closest(".pv-comments article, .menu-layer, .pv-add-comment, .sign-field") || talk.markAt(event)) return;
            // A press elsewhere lets go of the comment read; beside the document it closes the preview.
            if (at.closest(".pv-doc")) return talk.setActive(null);
            if (talk.active || talk.draft || talk.picking || talk.up) return talk.picking ? talk.setActive(null) : talk.putAway();
            if (!window.getSelection()?.isCollapsed) return;
            onClose?.();
          }}
        >
          <div className={`pv-ground${shown === "table" && !broken ? " left" : ""}`} style={sides}>
            <div className={seen ? "pv-doc seen" : "pv-doc"} ref={doc} onPointerDown={talk.onArea} onClick={talk.onPress} onContextMenu={(event) => seen && event.preventDefault()}>
              {file && broken && !missing && (
                <NoPreview file={file} message={failed?.message} onDownload={mayDownload && !failed?.shut ? download : undefined} onOpen={editing && editors ? () => openEditor(file) : undefined} />
              )}
              {/* One gone, or out of reach, says it can't be shown: the download is still offered where it was. */}
              {missing && <NoPreview file={file} unreachable onDownload={file && mayDownload ? download : undefined} />}
              {file && !broken && shown === "image" && <ImageView key={file.id} {...viewer} onNatural={setNatural} room={frame} />}
              {file && !broken && paged(shown) && <PdfView key={file.id} {...viewer} as={shown} onDocument={setPdf} />}
              {file && !broken && drawnByOffice(shown) && <OfficeView key={file.id} {...viewer} />}
              {file && !broken && (shown === "text" || shown === "markdown" || shown === "table") && <TextView key={file.id} {...viewer} as={shown === "markdown" && written ? "written" : shown} />}
              {file && !broken && shown === "archive" && <ArchiveView key={file.id} {...viewer} />}
              {file && !broken && (shown === "video" || shown === "audio") && <MediaView key={file.id} {...viewer} sound={shown === "audio"} stepped={stepped}
                  from={onClose ? 0 : askedTime()} onChapters={film.chapters} stamps={talk.stamps} onStamp={talk.setActive} />}
              {!file && !missing && (failed ? <NoPreview file={null} message={failed.message} /> : <Waiting />)}
              <div className="pv-marks" aria-hidden>
                {[...talk.marks].map(([key, boxes]) =>
                  boxes.map((box, index) => (
                    <i
                      key={`${key}${index}`}
                      data-mark={key}
                      className={`${tools.select === "area" ? "area" : "words"}${key === talk.lit ? " on" : ""}`}
                      style={box}
                    />
                  )),
                )}
                {talk.area && <i className="area on" style={talk.area} />}
              </div>
              {signs.layer}
              {talk.selected && !talk.draft && (
                <button
                  className="pv-add-comment"
                  style={{ top: talk.selected.top }}
                  aria-label={t("comment.add")}
                  title={t("comment.add")}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => talk.selected && talk.begin(talk.selected.draft)}
                >
                  <Icon name="comment" size={20} />
                </button>
              )}
            </div>
            {talk.beside && cards && <CommentCards {...cards} />}
          </div>
        </div>
        {talk.up && cards && <CommentSheet {...cards} onClose={talk.putAway} />}
        {file && (signs.panel || beside) && (
          <div className="pv-side">
            {signs.panel ?? film.pane ?? (beside === "labels" ? <LabelPanel file={file} onClose={() => setSide(null)} />
              : beside === "limits" ? <RestrictionsPane file={file} onClose={() => setSide(null)} /> : (
              <Details of={file} onClose={() => setSide(null)} title={t(beside === "approvals" ? "details.tabApprovals" : "menu.details")}
                only={beside === "approvals" ? "approvals" : "details"} approval={approvals.at} ask={approvals.ask} onApproval={approvals.onOpened} />
            ))}
          </div>
        )}
      </div>
      {previous && !full && (
        <button className="pv-step previous" aria-label={t("preview.previous")} title={t("preview.previous")} onClick={previous}>
          <Icon name="left" size={22} />
        </button>
      )}
      {next && !full && (
        <button className="pv-step next" aria-label={t("preview.next")} title={t("preview.next")} onClick={next}>
          <Icon name="right" size={22} />
        </button>
      )}
      {printing}<span className="unseen" role="status">{file ? t("preview.showing", { name: file.name }) : ""}</span>
    </div>
  );
}
