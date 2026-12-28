// Signatures in a PDF's preview: the band and the details of a request, and
// for one who edits the PDF, the fields to sign placed on it and asked for.
// Placing has a window of its own: a preview over a list opens one.
import { holds } from "../shell/holding";
import { openPlace } from "../shell/openPlace";
import { useEffect, useState, type ReactNode, type RefObject } from "react";
import type { DriveFile } from "../api";
import { useOfFile } from "../files/ofFile";
import { t } from "../i18n";
import { Icon } from "../icons";
import type { MenuItem } from "../Menu";
import { go } from "../router";
import { useDrive } from "../state";
import { PlacingLayer, SignedLayer, useLeaving } from "./FieldLayer";
import { RequestDialog } from "./RequestDialog";
import { SignatureBand } from "./SignatureBand";
import { SignatureDetails } from "./SignatureDetails";
import { ASK_SIGNATURES, signaturesApi, VIEW_SIGNATURES, type Places, type Signature } from "./signatures";
import { SignPanel } from "./SignPanel";
import { usePageBoxes } from "./usePageBoxes";
import "./signing.css";

export function useSigning({ file, pdf, doc, at, alone, redrawn }: {
  file: DriveFile | null; /** Whether a PDF is shown. */ pdf: boolean; doc: RefObject<HTMLDivElement | null>; /** The page read. */ at: number; alone: boolean; /** What moves the pages as it changes. */ redrawn: unknown[];
}): { band: ReactNode; layer: ReactNode; panel: ReactNode; save: ReactNode; offer: MenuItem | null; /** Closes its panel, where it is open. */ leave: (() => void) | null } {
  const { fail, notify, refresh, openDialog } = useDrive();
  const id = pdf ? file?.id : undefined;
  const { now: signature, put: setSignature } = useOfFile<Signature>(id, signaturesApi.get);
  // Of a locked file the fields and the request stand there still, greyed, and the panel says why.
  const locked = signature?.capabilities.canRequestUnlocked === true;
  const asks = locked || signature?.capabilities.canRequest === true;
  const [places, setPlaces] = useState<Places | null>(null);
  const [changed, setChanged] = useState(false);
  const [signer, setSigner] = useState(0);
  // The document the PDF was made of, where an editor brought it (office-web signing.ts).
  const [source, setSource] = useState<{ id: string; revision?: string }>();
  const [selected, setSelected] = useState<string | null>(null);
  const [details, setDetails] = useState(false);
  // The panel closed leaves the fields on their pages: a field's window, and the button that asks for signatures, open it again.
  const [folded, setFolded] = useState(false);
  const boxes = usePageBoxes(doc, ...redrawn, places !== null, folded, details, signature !== null);
  useLeaving(selected !== null, () => setSelected(null));
  useEffect(() => (setPlaces(null), setChanged(false), setDetails(false)), [id]);
  // What the page's address asks for, once it is known how the PDF's signatures stand.
  const known = signature !== null;
  useEffect(() => {
    if (!signature) return;
    const address = new URLSearchParams(window.location.search);
    if (alone && address.has(VIEW_SIGNATURES)) {
      window.history.replaceState(window.history.state, "", window.location.pathname);
      return setDetails(signature.status !== "NONE");
    }
    if (!alone || !address.has(ASK_SIGNATURES)) return;
    if (address.get("source")) setSource({ id: address.get("source") ?? "", revision: address.get("revision") ?? undefined });
    window.history.replaceState(window.history.state, "", window.location.pathname);
    if (asks) start(signature);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, known]);
  // Fields placed and not kept are asked after before they are lost.
  useEffect(() => {
    holds("signing", changed);
    return () => holds("signing", false);
  }, [changed]);
  const start = (from: Signature) => {
    const kept = from.places;
    setPlaces({ signers: kept.signers.length ? kept.signers : [t("sign.labelOf", { n: 1 })], fields: kept.fields });
    setSigner(0);
    setFolded(false);
    signaturesApi.ready();
  };
  if (!file || !signature) return { band: null, layer: null, panel: null, save: null, offer: null, leave: null };
  const change = (next: Places) => {
    setPlaces(next);
    setChanged(true);
    setSigner((now) => Math.min(now, next.signers.length - 1));
  };
  const told = (now: Signature) => (setSignature(now), refresh());
  const keep = () => places && signaturesApi.savePlaces(file.id, places).then((now) => (setSignature(now), setChanged(false), notify(t("sign.saved"))), fail);
  const isRequest = signature.status !== "NONE";
  const open = () => {
    if (places) return setFolded(false);
    if (isRequest) return setDetails(true);
    if (!alone) return void openPlace(`/drive/file/d/${file.id}/view?${ASK_SIGNATURES}=1`);
    start(signature);
  };
  const signAt = `/drive/file/d/${file.id}/sign`;
  const sign = () => (alone ? go(signAt) : openPlace(signAt));
  // A signer it waits for has it all on the band.
  const offer: MenuItem | null = signature.capabilities.canSign ? null : isRequest || asks ? { label: t(isRequest ? "sign.view" : "sign.ask"), icon: "signature", onSelect: open } : null;
  return {
    offer,
    leave: places ? (folded ? null : () => setFolded(true)) : details ? () => setDetails(false) : null,
    // None leaves the place to the file's approvals (Preview.tsx).
    band: isRequest ? <SignatureBand signature={signature} onChange={told} onSign={sign} onDetails={() => setDetails(true)} open={details} /> : null,
    layer: places ? (
      <PlacingLayer boxes={boxes} places={places} locked={locked} selected={selected} onSelect={setSelected} onChange={change} folded={folded} onFold={setFolded} />
    ) : isRequest ? <SignedLayer boxes={boxes} signature={signature} /> : null,
    panel: places && folded ? null : places ? (
      <SignPanel
        places={places} locked={locked} signer={signer} onSigner={setSigner} onPlaces={change} boxes={boxes} doc={() => doc.current} at={at}
        onRequest={() => openDialog(<RequestDialog file={file} places={places} source={source} onAsked={refresh} />)}
        onClose={() => setFolded(true)}
      />
    ) : details ? <SignatureDetails signature={signature} onChange={told} onClose={() => setDetails(false)} /> : null,
    save: places && changed ? <button className="sign-save" disabled={locked} onClick={() => void keep()}>{t("sign.save")}</button> : null,
  };
}

/** The button beside Comment that asks for signatures, or shows how they stand. */
export function SignTool({ offer }: { offer: MenuItem | null }) {
  if (!offer || typeof offer !== "object" || !("label" in offer) || !("onSelect" in offer)) return null;
  return (
    <button className="pv-comment-button" onClick={offer.onSelect}>
      <Icon name="signature" size={20} /> {offer.label}
    </button>
  );
}
