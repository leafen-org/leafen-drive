// A PDF's pages one under another, each drawn as it comes near, its words
// over it to pick and find, its links to follow.
import { pickFromBeside } from "@leafen/shared-web/pickedBeside";
import { keepPicksToWords } from "@leafen/shared-web/pickedWords";
import { logFailure } from "@leafen/shared-web/failureLog";
import { sameSheet } from "@leafen/shared-web/sameSheet";
import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { pictureOfPreview } from "../files/pictures";
import { t } from "../i18n";
import { Icon } from "../icons";
import { PAGE_WIDTH, type Shown } from "./kinds";
import { boxOn, drawPage, openPdf, pdfJs, type OpenedPdf, type PdfDocument, type PdfPage, type PdfViewport } from "./pdf";
import { onlySeen, openSeen } from "./seen";
import { rtfPages } from "./rtf";
import { bandOf } from "./sheetBands";
import { failureOf, type ViewerProps } from "./viewer";
import { PasswordAsked } from "./PasswordAsked";
import { Waiting } from "./Waiting";

const NEAR = "1200px 0px";
const besideWords = (box: HTMLDivElement | null) => (box ? pickFromBeside(box) : undefined);

export function PdfView({ file, as, zoom, onDrawn, onFailed, onDocument }: ViewerProps & { as?: Shown; onDocument: (document: PdfDocument | null) => void }) {
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [sizes, setSizes] = useState<{ width: number; height: number }[]>([]);
  const [password, setPassword] = useState<{ wrong: boolean; give: (text: string) => void } | null>(null);
  // A workbook's sheet shown, where its pages are its sheets' (seen.ts).
  const [sheet, setSheet] = useState(0);
  // The sheet read, of its file: it stays the one shown as another saves the file.
  const reading = useRef<{ of: string; name: string; names: string[] }>({ of: file.id, name: "", names: [] });
  if (pdf?.sheets && reading.current.of === file.id) Object.assign(reading.current, { name: pdf.sheets[sheet]?.name ?? "", names: pdf.sheets.map((one) => one.name) });
  const letters = useRef<HTMLDivElement>(null);
  const tell = useRef({ onDrawn, onFailed, onDocument });
  tell.current = { onDrawn, onFailed, onDocument };
  // The one read: open till what another saved over it is, or another file, or none, is shown.
  const open = useRef<OpenedPdf | null>(null);
  useEffect(() => () => {
    open.current?.close();
    open.current = null;
    tell.current.onDocument(null);
  }, [file.id]);
  useEffect(() => {
    let live = true;
    let coming: OpenedPdf | null = null;
    (async () => {
      const source = onlySeen(file) || as === "scan" ? null
        : as === "rtf" ? { data: (await rtfPages(file)).slice() } : { url: new URL(await api.contentLink(file.id), window.location.origin).href };
      if (!live) return;
      const opened: OpenedPdf = source === null ? await openSeen(file) : await openPdf(source, (wrong) =>
        new Promise<string>((give) => live && setPassword({ wrong, give: (text) => (setPassword(null), give(text)) })));
      if (!live) return opened.close();
      coming = opened;
      const first = (await opened.document.getPage(1)).getViewport({ scale: 1 });
      if (!live) return;
      coming = null;
      open.current?.close();
      open.current = opened;
      // Pages are taken to be the size they had, or the first's, until each is drawn.
      const again = reading.current.of === file.id;
      setSizes((had) => Array.from({ length: opened.document.numPages }, (_, index) => (again && had[index]) || { width: first.width, height: first.height }));
      const { sheets = [] } = opened.document, was = again ? sameSheet(reading.current, sheets.map((one) => one.name)) : -1;
      reading.current = { of: file.id, name: "", names: [] };
      setSheet(was >= 0 ? was : Math.max(0, sheets.findIndex((one) => one.active)));
      setPdf(opened.document);
      tell.current.onDocument(opened.document);
      // The drive's lists show its picture to all who may see the file, the password or not; the server draws a TIFF's itself.
      if (!opened.shut && (as ?? "pdf") === "pdf") pictureOfPreview(file, { pdf: opened.document });
    })().catch((error: unknown) => live && tell.current.onFailed(failureOf(error)));
    return () => {
      live = false;
      coming?.close();
    };
  }, [file.id, file.headRevisionId]);
  useEffect(() => {
    if (pdf) tell.current.onDrawn();
  }, [pdf, zoom, sizes]);
  if (password) return <PasswordAsked wrong={password.wrong} onGive={password.give} />;
  if (!pdf) return <Waiting />;
  const sheets = pdf.sheets ?? [];
  const shownSheet = sheets[sheet];
  // How large a sheet's letters and numbers are, where it tells: they keep their place as it scrolls.
  const heads = shownSheet?.heads && { width: (shownSheet.heads.width * zoom) / 100, height: (shownSheet.heads.height * zoom) / 100 };
  // A sheet's pages alone, one under another; every page where there are no sheets.
  const shownPages = sizes.map((size, index) => ({ size, index }))
    .filter(({ index }) => !shownSheet || (index >= shownSheet.firstPage - 1 && index < shownSheet.firstPage - 1 + shownSheet.pages));
  // What the drawn pages leave out is said above them: a workbook's sheets past those drawn, a sheet's rows and columns,
  // a document's pages.
  const sheetsCut = shownSheet && pdf.cut?.sheets
    ? t("preview.sheetsHeld", { count: pdf.cut.sheets, shown: sheets.length }) : "";
  const cut = shownSheet?.cut
    ? t("preview.sheetHolds", { rows: t("preview.rows", { count: shownSheet.cut.rows }), columns: t("preview.columns", { count: shownSheet.cut.columns }) })
    : !shownSheet && pdf.cut?.pages ? t("preview.pagesHeld", { count: pdf.cut.pages, shown: sizes.length }) : "";
  const pages = (
    <>
      {sheetsCut && <p className="pv-cut pv-pages-cut">{sheetsCut}</p>}
      {cut && <p className="pv-cut pv-pages-cut">{cut}</p>}
      {shownPages.map(({ size, index }) => {
        // A document's pages are drawn one width, a sheet's as large as the sheet is: its size in the file is in points.
        const width = ((sheets.length ? (size.width * 4) / 3 : PAGE_WIDTH) * zoom) / 100;
        return (
          <Page
            key={index}
            pdf={pdf}
            index={index}
            width={width}
            height={(width * size.height) / size.width}
            numbers={heads?.width}
            onCanvas={heads && index === shownPages[0].index ? (canvas) => letters.current?.replaceChildren(
              bandOf(canvas, width, width, heads.height, "letters"), bandOf(canvas, width, heads.width, heads.height, "corner", heads.height),
            ) : undefined}
            onSize={(found) =>
              setSizes((all) => (all[index].width === found.width && all[index].height === found.height ? all : all.map((one, at) => (at === index ? found : one))))
            }
          />
        );
      })}
    </>
  );
  if (!sheets.length) return <div className="pv-pages" ref={besideWords}>{pages}</div>;
  // A workbook's sheet scrolls over its tabs, which stand at the window's foot, as the one its reader may take.
  return (
    <div className="pv-sheet">
      {/* Each sheet from its corner; the keys that scroll the stage scroll it. */}
      <div key={sheet} className="pv-sheet-pages" tabIndex={0} ref={(box) => void (document.activeElement?.matches(".pv-stage") && box?.focus({ preventScroll: true }))}>
        {heads && <div className="pv-sheet-letters" ref={letters} style={{ height: heads.height, marginBottom: -heads.height }} aria-hidden />}
        {pages}
      </div>
      <div className="pv-sheet-tabs" role="tablist" aria-label={t("preview.sheets")}>
        {sheets.map((one, at) => (
          <button key={at} role="tab" className={at === sheet ? "on" : ""} aria-selected={at === sheet} onClick={() => setSheet(at)}>
            {one.name}
          </button>
        ))}
      </div>
    </div>
  );
}

function Page({ pdf, index, width, height, numbers, onCanvas, onSize }: {
  pdf: PdfDocument; index: number; width: number; height: number; /** How wide a sheet's rows' numbers are on it, which keep their place. */ numbers?: number;
  /** Told of its picture once drawn. */ onCanvas?: (canvas: HTMLCanvasElement) => void; onSize: (size: { width: number; height: number }) => void;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(false);
  const size = useRef(onSize);
  size.current = onSize;
  const told = useRef(onCanvas);
  told.current = onCanvas;
  useEffect(() => {
    // A sheet's scroll in a box of their own, which is what they come near to.
    const watch = new IntersectionObserver((entries) => setNear(entries[entries.length - 1].isIntersecting), { rootMargin: NEAR, root: box.current?.closest(".pv-sheet-pages") });
    if (box.current) watch.observe(box.current);
    return () => watch.disconnect();
  }, []);
  useEffect(() => {
    const holder = box.current;
    if (!near || !holder) return;
    let live = true;
    let drawn: PdfPage | null = null;
    void (async () => {
      const page = await pdf.getPage(index + 1);
      if (!live) return;
      drawn = page;
      const whole = page.getViewport({ scale: 1 });
      size.current({ width: whole.width, height: whole.height });
      const canvas = document.createElement("canvas");
      const viewport = await drawPage(page, canvas, width);
      if (!live) return;
      const words = document.createElement("div");
      words.className = "pv-words";
      words.style.setProperty("--total-scale-factor", String(viewport.scale));
      const links = document.createElement("div");
      links.className = "pv-links";
      holder.replaceChildren(canvas, ...(numbers ? [bandOf(canvas, width, numbers, height, "numbers", height)] : []), words, links);
      told.current?.(canvas);
      // Its links apart from its words: neither waits for the other, nor goes with it.
      layLinks(pdf, page, viewport, links).catch((error: unknown) => live && logFailure("drive", { code: "pdf.links", error }));
      const { TextLayer } = await pdfJs();
      await new TextLayer({ textContentSource: page.streamTextContent(), container: words, viewport }).render();
      if (!live) return;
      keepPicksToWords(words);
      holder.dataset.drawn = "1";
      holder.dispatchEvent(new CustomEvent("drawn"));
    })().catch((error: unknown) => live && logFailure("drive", { code: "pdf.page", error }));
    return () => {
      live = false;
      delete holder.dataset.drawn;
      holder.replaceChildren();
      drawn?.cleanup();
    };
  }, [near, pdf, index, width, height, numbers]);
  return <div ref={box} className="pv-page" data-page={index} style={{ width, height }} />;
}

/** Lays a page's links over its words, in `over`: a web page's or a letter's opens beside the preview, one within the PDF goes to its page. */
async function layLinks(pdf: PdfDocument, page: PdfPage, viewport: PdfViewport, over: HTMLElement): Promise<void> {
  for (const note of await page.getAnnotations()) {
    if (note.subtype !== "Link" || (!note.dest && !/^(https?:|mailto:)/iu.test(note.url ?? ""))) continue;
    const link = document.createElement("a");
    for (const [side, px] of Object.entries(boxOn(viewport, note.rect))) link.style.setProperty(side, `${px}px`);
    if (note.url) {
      link.href = note.url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.title = note.url;
    } else {
      link.href = "#";
      link.onclick = (event) => {
        event.preventDefault();
        void goTo(pdf, note.dest, over);
      };
    }
    over.append(link);
  }
}

/** Follows a link within the PDF to its page. */
async function goTo(pdf: PdfDocument, named: unknown, from: HTMLElement): Promise<void> {
  const place = typeof named === "string" ? await pdf.getDestination(named) : named;
  if (!Array.isArray(place)) return;
  const page = typeof place[0] === "number" ? place[0] : await pdf.getPageIndex(place[0]);
  from.closest(".pv-doc")?.querySelector(`[data-page="${page}"]`)?.scrollIntoView();
}

/**
 * The pages small, beside them: the one read marked, a press goes to it; the button over them that shows them or puts them
 * away; and at the foot the one that puts that pane away whole or shows it: each says what it will do.
 */
export function PdfThumbs({ shown, onShow, pane, onPane, ...pages }: {
  pdf: PdfDocument; at: number; onGo: (page: number) => void; shown: boolean; onShow: (shown: boolean) => void; pane: boolean; onPane: (shown: boolean) => void;
}) {
  const thumbsSaid = t(shown ? "preview.hideThumbnails" : "preview.showThumbnails");
  const paneSaid = t(pane ? "preview.hideNavigation" : "preview.showNavigation");
  return (
    <>
      {pane && (
        <button className="icon-button on-dark pv-thumbs-button" aria-pressed={shown} aria-label={thumbsSaid} title={thumbsSaid} onClick={() => onShow(!shown)}>
          <Icon name="picture" size={20} />
        </button>
      )}
      {pane && shown && <Thumbs {...pages} />}
      <button className="icon-button on-dark pv-thumbs-button pv-pane-button" aria-label={paneSaid} title={paneSaid} onClick={() => onPane(!pane)}>
        <Icon name="sidePane" size={20} />
      </button>
    </>
  );
}

function Thumbs({ pdf, at, onGo }: { pdf: PdfDocument; at: number; onGo: (page: number) => void }) {
  const list = useRef<HTMLOListElement>(null);
  // Pages are taken to be in the first's shape until each is drawn.
  const [first, setFirst] = useState<number>();
  useEffect(() => {
    let live = true;
    pdf.getPage(1).then((page) => live && setFirst(shapeOf(page)), () => undefined);
    return () => void (live = false);
  }, [pdf]);
  useEffect(() => {
    list.current?.children[at]?.scrollIntoView({ block: "nearest" });
  }, [at]);
  return (
    <ol className="pv-thumbs" ref={list} aria-label={t("preview.thumbnails")}>
      {Array.from({ length: pdf.numPages }, (_, index) => (
        <li key={index}>
          <span aria-hidden>{index + 1}</span>
          <button className={at === index ? "on" : ""} aria-label={t("preview.pageNumber", { n: index + 1 })} aria-current={at === index || undefined} onClick={() => onGo(index)}>
            <Thumb pdf={pdf} index={index} first={first} />
          </button>
        </li>
      ))}
    </ol>
  );
}

/** A page's width over its height. */
const shapeOf = (page: PdfPage): number => {
  const { width, height } = page.getViewport({ scale: 1 });
  return width / height;
};

/** How wide a small page is, as preview.css has it. */
const THUMB_WIDTH = 74;
/** A small page is drawn at least so many times as large, and made small: a line is a point wide at the least, and a table's drawn at its size would run together. */
const FINER = 4;

function Thumb({ pdf, index, first }: { pdf: PdfDocument; index: number; first?: number }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [own, setOwn] = useState<number>();
  useEffect(() => {
    const target = canvas.current;
    if (!target) return;
    let live = true;
    const watch = new IntersectionObserver((entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      watch.disconnect();
      void (async () => {
        const page = await pdf.getPage(index + 1);
        if (!live) return;
        const large = document.createElement("canvas"), ratio = window.devicePixelRatio || 1;
        await drawPage(page, large, THUMB_WIDTH, Math.max(FINER, ratio * 2));
        if (!live) return;
        setOwn(shapeOf(page));
        target.width = Math.round(THUMB_WIDTH * ratio);
        target.height = Math.max(1, Math.round((target.width * large.height) / large.width));
        const small = target.getContext("2d");
        if (!small) return;
        small.imageSmoothingQuality = "high";
        small.drawImage(large, 0, 0, target.width, target.height);
      })().catch(() => undefined);
    }, { rootMargin: "400px 0px" });
    watch.observe(target);
    return () => {
      live = false;
      watch.disconnect();
    };
  }, [pdf, index]);
  return <canvas ref={canvas} style={{ aspectRatio: own ?? first }} aria-hidden />;
}
