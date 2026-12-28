// A Word, Excel, PowerPoint or Hangul file drawn to read with the office's
// one reading module, its pages as wide as a PDF's.
import { useEffect, useRef, useState } from "react";
import { numberPages } from "@leafen/shared-web/commentParts";
import { hangulHeld } from "@leafen/shared-web/hangulShut";
import { api } from "../api";
import { t } from "../i18n";
import { drawHangul, drawLight, drawNewer, editorKind, useOfficeOff } from "../files/editors";
import { useOffline } from "../offline/offline";
import { FramedView } from "./FramedView";
import { PAGE_WIDTH } from "./kinds";
import { PasswordAsked } from "./PasswordAsked";
import { failureOf, type ViewerProps } from "./viewer";
import { WaitingForFile } from "./Waiting";

/** With the office off on the server, the pages' own preview draws it in its place. */
export function OfficeView(props: ViewerProps) {
  return useOfficeOff() ? <FramedView {...props} /> : <Drawn {...props} />;
}

function Drawn({ file, zoom, onDrawn, onFailed, onHeld }: ViewerProps) {
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLElement>(null);
  const tell = useRef({ onDrawn, onFailed, onHeld });
  tell.current = { onDrawn, onFailed, onHeld };
  const kind = editorKind(file.mimeType);
  const sheet = kind === "spreadsheets";
  // Until the file is read and its drawing begun — its engine fetched the
  // first time, a Hangul file's for seconds — the stage says it is loading,
  // as it does for the other kinds, rather than lying empty. A newer version of
  // it comes behind the one shown, which stays till it is drawn.
  const drawing = `${file.id} ${kind}`;
  // Written in on this device without the server, it is read again too.
  const written = useOffline().unsent[file.id] ?? "";
  const version = `${drawing} ${file.headRevisionId ?? ""} ${written}`;
  const [drawnOf, setDrawnOf] = useState("");
  const shows = useRef("");
  // One version is drawn at a time.
  const busy = useRef<Promise<unknown>>(Promise.resolve());
  // One kept shut by a password, and the one given for it, as it is asked for a PDF's.
  const [shut, setShut] = useState<{ wrong: boolean } | null>(null);
  const [password, setPassword] = useState<{ of: string; version: string; text: string } | null>(null);
  const given = password?.of === drawing ? password : null;
  // How many times its content was asked for: again where it stopped coming.
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    const at = root.current;
    const bar = tabs.current;
    if (!at || !bar) return;
    let live = true;
    const reading = new AbortController();
    const mark = () => {
      const pages = numberPages(at);
      // The first page or sheet to be seen takes the loading words' place at once: a document's aren't till its lines stand.
      if (at.style.visibility !== "hidden" && (pages.length || at.querySelector("canvas, table"))) setDrawnOf(drawing);
      tell.current.onDrawn();
    };
    (async () => {
      const bytes = await api.content(file.id, reading.signal);
      await busy.current;
      if (!live) return;
      tell.current.onHeld?.(kind === "hwp" ? hangulHeld(bytes) : null);
      const draw = () => (kind === "hwp" ? drawHangul(bytes, at, given?.text) : drawLight(file, bytes, at, bar, given?.text));
      const coming = kind && shows.current === drawing ? drawNewer(kind, at, bar, draw) : draw();
      busy.current = coming.catch(() => undefined);
      const drawn = await coming;
      if (drawn) shows.current = drawing;
      if (!live) return;
      if (!drawn) return tell.current.onFailed();
      setDrawnOf(drawing);
      mark();
      setShut(null);
    })().catch((error: unknown) => {
      if (!live) return;
      const why = (error as { why?: string } | null)?.why;
      if (why === "asked" || why === "wrong") return setShut({ wrong: why === "wrong" && given?.version === version });
      if (why === "unknown") return tell.current.onFailed({ message: t("preview.passwordUnknown") });
      if (why === "distribution") return tell.current.onFailed({ message: t("preview.distribution") });
      tell.current.onFailed(failureOf(error));
    });
    const grown = new MutationObserver(() => live && mark());
    grown.observe(at, { childList: true, subtree: true });
    const seen = new MutationObserver(() => live && mark());
    seen.observe(at, { attributes: true, attributeFilter: ["style"] });
    return () => {
      live = false;
      reading.abort();
      grown.disconnect();
      seen.disconnect();
    };
  }, [file.id, file.headRevisionId, written, kind, drawing, version, given, asked]);
  useEffect(() => {
    // The drawing fits its pages to its width as the window changes.
    window.dispatchEvent(new Event("resize"));
    tell.current.onDrawn();
  }, [zoom]);
  const width = (PAGE_WIDTH * zoom) / 100;
  return (
    <>
    {shut && <PasswordAsked wrong={shut.wrong} onGive={(text) => (setShut(null), setPassword({ of: drawing, version, text }))} />}
    <div hidden={Boolean(shut)} className={sheet ? "pv-sheet" : "pv-office"} style={sheet ? undefined : { width }}>
      {drawnOf !== drawing && <WaitingForFile id={file.id} onAgain={() => setAsked((times) => times + 1)} />}
      <div className="light" ref={root} data-extent="used" data-fit="each" style={sheet ? { zoom: zoom / 100 } : undefined} />
      <nav className="sheets" ref={tabs} hidden={!sheet} />
    </div>
    </>
  );
}
