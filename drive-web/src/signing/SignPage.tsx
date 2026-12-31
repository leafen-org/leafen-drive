// Where a signer signs a PDF (/drive/file/d/<ID>/sign): its pages with their
// own fields to fill in, a tag that goes from one to the next, and the band
// that gives the signatures once all are filled in. Someone who isn't waited
// for sees the PDF.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Boxes } from "@leafen/shared-web/boxFault";
import { api, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { useOfFile } from "../files/ofFile";
import { Dialog } from "../dialogs/Dialog";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Split } from "../preview/Head";
import { nextZoom, PAGE_WIDTH } from "../preview/kinds";
import type { PdfDocument } from "../preview/pdf";
import { PdfView } from "../preview/PdfView";
import { usePages } from "../preview/usePages";
import { ApiError } from "../refusals";
import { go } from "../router";
import { useQuickShare } from "../share/quickShare";
import { useDrive } from "../state";
import { AccessNeeded } from "../views/AccessNeeded";
import { AdoptDialog, initialsOf } from "./AdoptDialog";
import { Given } from "./FieldLayer";
import { SignBar } from "./SignBar";
import { SignatureBand } from "./SignatureBand";
import { SignatureDetails } from "./SignatureDetails";
import { signaturesApi, type Mark, type Signature, type SignField } from "./signatures";
import { usePageBoxes } from "./usePageBoxes";
import "../preview/styles";
import "./signing.css";
import { Balloon } from "../shell/Balloon";
import { namePlaceTab } from "../shell/tabTitle";

/** The PDF and how its signatures stand, as they are together. */
type Signed = { file: DriveFile; signature: Signature };
const readToSign = async (id: string): Promise<Signed> => {
  const [file, signature] = await Promise.all([api.get(id), signaturesApi.get(id)]);
  return { file, signature };
};

export function SignPage({ id }: { id: string }) {
  const { about, fail, openDialog, closeDialog } = useDrive();
  const actions = useActions();
  const [missing, setMissing] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const { now, put } = useOfFile<Signed>(id, readToSign, undefined, (error) => (error instanceof ApiError && error.status === 404 ? setMissing(true) : fail(error)));
  // One who isn't waited for — any more, as the request was taken back or refused while they filled it in — goes to the PDF.
  const waited = now?.signature.capabilities.canSign === true;
  const file = waited ? now.file : null, signature = waited ? now.signature : null;
  useEffect(() => {
    if (file) return namePlaceTab(file.name);
    if (now) (closeDialog(), go(`/drive/file/d/${id}/view`, true));
  }, [now]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (waited) signaturesApi.ready();
  }, [waited]);
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [zoom, setZoom] = useState(100);
  const [drawn, setDrawn] = useState(0);
  const [details, setDetails] = useState(false);
  const [name, setName] = useState(about.user.displayName);
  const [mark, setMark] = useState<Mark | null>(null);
  const [initials, setInitials] = useState<Mark | null>(null);
  const [named, setNamed] = useState(false);
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [at, setAt] = useState<string | null>(null);
  // The tag stands by the pages' top till it is pressed, and from then on by the field it leads to.
  const [led, setLed] = useState(false);
  const [adopting, setAdopting] = useState<SignField | null>(null);
  const stage = useRef<HTMLDivElement>(null);
  const doc = useRef<HTMLDivElement>(null);
  const boxes = usePageBoxes(doc, drawn, zoom, details);
  const { pages, goPage } = usePages({ doc, stage, drawn, on: true, count: pdf?.numPages, id });
  const quick = useQuickShare(file);
  const fitZoom = () => setZoom(Math.max(25, Math.round((((stage.current?.clientWidth ?? PAGE_WIDTH) - 32) / PAGE_WIDTH) * 100)));
  // Where a page is wider than the window, it starts as wide as the window.
  useEffect(() => {
    if ((stage.current?.clientWidth ?? PAGE_WIDTH) - 32 < PAGE_WIDTH) fitZoom();
  }, [id]);
  const position = signature?.signers?.findIndex((signer) => signer.me && signer.status === "PENDING") ?? -1;
  const mine = useMemo(
    () => (signature?.places.fields ?? []).filter((field) => field.signer === position).sort((a, b) => a.page - b.page || a.rect.y - b.rect.y || a.rect.x - b.rect.x),
    [signature, position],
  );
  const filled = (field: SignField) =>
    field.type === "date" || (field.type === "signature" ? mark !== null : field.type === "initials" ? initials !== null : field.type === "name" ? named && Boolean(name.trim()) : Boolean(texts[field.id]?.trim()));
  const left = mine.filter((field) => !filled(field));
  /** Brings a field to the middle of the window, where the tag points at it. */
  const show = useCallback((field?: SignField) => {
    setAt(field?.id ?? null);
    const element = field && doc.current?.querySelector<HTMLElement>(`[data-field="${field.id}"]`);
    element?.scrollIntoView({ block: "center", behavior: "smooth" });
    element?.querySelector("input")?.focus({ preventScroll: true });
  }, []);
  const next = () => (setLed(true), show(left.find((field) => field.id !== at) ?? left[0]));
  const press = (field: SignField) => {
    setAt(field.id);
    if (field.type === "name" && name.trim() && mark) return setNamed(true);
    setAdopting(field);
  };
  const adopt = (whole: string, taken: Mark) => {
    const field = adopting;
    setAdopting(null);
    setName(whole);
    setNamed(true);
    if (field?.type === "initials") setInitials(taken);
    else {
      setMark(taken);
      // Initials go with the signature until they are drawn on their own.
      if (!initials && mine.some((each) => each.type === "initials")) setInitials({ text: initialsOf(whole) });
    }
  };
  const done = () => {
    if (left.length) return next();
    openDialog(
      <DoneDialog
        name={name.trim()}
        address={about.user.emailAddress}
        onYes={async () => {
          await signaturesApi.sign(id, { name: name.trim(), signature: mark ?? undefined, initials: initials ?? undefined, texts });
          closeDialog();
          go(`/drive/file/d/${id}/view`, true);
        }}
      />,
    );
  };
  if (missing) return <AccessNeeded id={id} />;
  const pointed = led || !left.length ? mine.find((field) => field.id === at) : undefined;
  const tagBox = boxes.find((each) => each.page === (pointed ?? mine[0])?.page);
  return (
    <div className={`preview alone signing${details ? " with-details" : ""}`}>
      {signature && (
        <SignatureBand
          signature={signature} onChange={() => go(`/drive/file/d/${id}/view`, true)}
          onDone={done} doneReady={!left.length} onDetails={() => setDetails(true)} open={details}
        />
      )}
      <div className="sign-head">
        {file && <KindIcon kind={shownKind(file)} size={24} />}
        <h1>{file?.name ?? ""}</h1>
        {file && <span className="sign-locked"><Icon name="lock" size={20} label={t("keep.lockedMark")} /></span>}
        <span className="grow" />
        {file && file.capabilities?.canDownload !== false && (
          <button className="icon-button on-dark" aria-label={t("preview.download")} title={t("preview.download")} onClick={() => void actions.download([file])}>
            <Icon name="download" size={20} />
          </button>
        )}
        {file && <Split primary label={t("menu.share")} icon={<Icon name="people" size={18} />} sign={<Icon name="share" size={20} />}
          items={quick.items} moreLabel={t("preview.quickShare")} onClick={() => actions.share(file)} />}
      </div>
      <div className="pv-body">
        <div className="pv-stage" ref={stage}>
          <div className="pv-ground">
            <div className="pv-doc" ref={doc}>
              {file && failed === null && <PdfView file={file} zoom={zoom} onDrawn={() => setDrawn((times) => times + 1)} onFailed={(failure) => setFailed(failure?.message ?? "")} onDocument={setPdf} />}
              {failed !== null && <p className="pv-waiting">{failed || t("preview.noPreview")}</p>}
              <div className="sign-layer filling">
                {mine.map((field) => {
                  const box = boxes.find((each) => each.page === field.page);
                  if (!box) return null;
                  const place = { left: box.left + field.rect.x * box.width, top: box.top + field.rect.y * box.height, width: field.rect.w * box.width, height: field.rect.h * box.height };
                  const type = t(`sign.type.${field.type}`);
                  const given = { signature: mark ?? undefined, initials: initials ?? undefined, texts, date: new Date().toLocaleDateString("sv") };
                  return (
                    <div key={field.id} data-field={field.id} className={`fill-field ${field.type}${filled(field) ? " filled" : ""}${field.id === at ? " at" : ""}`} style={place}>
                      {field.type === "date" ? (
                        <Given field={field} name={name} signed={given} box={box} />
                      ) : field.type === "text" ? (
                        <input
                          aria-label={field.label || type} placeholder={field.label || undefined} maxLength={1000} value={texts[field.id] ?? ""} style={{ fontSize: ((field.fontSize ?? 11) * box.width) / 595 }}
                          onFocus={() => setAt(field.id)} onChange={(event) => setTexts({ ...texts, [field.id]: event.target.value })}
                        />
                      ) : (
                        <button aria-label={filled(field) ? t("sign.changeField", { type }) : type} onClick={() => press(field)}>
                          {filled(field) ? <Given field={field} name={name} signed={given} box={box} /> : <><span>{t(field.type === "signature" ? "sign.giveSignature" : `sign.type.${field.type}`)}</span><Icon name="arrowDown" size={16} /></>}
                        </button>
                      )}
                    </div>
                  );
                })}
                {tagBox && !pointed && <button className="sign-tag" style={{ marginInlineStart: tagBox.left }} onClick={next}>{t("sign.start")}</button>}
                {tagBox && pointed && (
                  <button className="sign-tag going" style={{ top: tagBox.top + (pointed.rect.y + pointed.rect.h / 2) * tagBox.height, left: tagBox.left }} onClick={next}>
                    {left.length ? t(`sign.type.${pointed.type}`) : t("sign.allFilled")}
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>
        {details && file && signature && <div className="pv-side"><SignatureDetails signature={signature} onChange={(signature) => put({ file, signature })} onClose={() => setDetails(false)} /></div>}
      </div>
      {pages && (
        <SignBar
          stage={stage} pages={pages} onGo={goPage} onFit={fitZoom}
          onSmaller={() => setZoom(nextZoom(zoom, -1, false))} onLarger={() => setZoom(nextZoom(zoom, 1, false))}
        />
      )}
      {/* All filled in, what is left is said where it is done. */}
      {!left.length && led && !adopting && <Balloon to=".sign-band-main" side="under">{t("sign.finishHere")}</Balloon>}
      <Boxes>{adopting && <AdoptDialog name={name} initials={adopting.type === "initials"} onAdopt={adopt} onClose={() => setAdopting(null)} />}</Boxes>
    </div>
  );
}

/** What is kept of the signer, before they give their signature. */
function DoneDialog({ name, address, onYes }: { name: string; address: string; onYes: () => Promise<void> }) {
  const { closeDialog, fail } = useDrive();
  const [busy, setBusy] = useState(false);
  const yes = () => {
    setBusy(true);
    onYes().catch((error: unknown) => (setBusy(false), fail(error)));
  };
  return (
    <Dialog
      title={t("sign.doneTitle")}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="pill-button primary" disabled={busy} onClick={yes}>{t("sign.doneYes")}</button>
        </>
      }
    >
      <p className="dialog-text">{address ? t("sign.doneBody", { name, address }) : t("sign.doneBodyNoAddress", { name })}</p>
    </Dialog>
  );
}
