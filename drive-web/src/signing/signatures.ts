// A PDF's electronic signatures, by the drive's API (files/{id}/signature):
// the fields to sign it was given, the request it is of, and what each signer
// gives.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer } from "../refusals";
import type {
  Signature, SignatureAsk, SignatureCancel, SignatureField, SignatureGiven, SignatureLogEntry, SignatureMark, SignaturePlaces, SignatureRect, SignatureSigned, SignatureSigner, SignatureWriting,
} from "../signaturesWire.generated";

export type FieldType = SignatureField["type"];
/** In parts of a page as it is shown, from its top left. */
export type Rect = SignatureRect;
export type SignField = SignatureField;
export type Places = SignaturePlaces;
/** A signature: words, or a drawing's lines in parts of its width and height. */
export type Mark = SignatureMark;
export type Signed = SignatureSigned;
export type Signer = SignatureSigner;
export type LogKind = SignatureLogEntry["kind"];
export type { Signature };

/** How a request stands, as the band and the details say it: once all have signed, its file may hold something else than what they signed. */
export const standing = (signature: Signature): Signature["status"] | "CHANGED" | "UNKNOWN" =>
  signature.status === "COMPLETED" && signature.content && signature.content !== "SIGNED" ? signature.content : signature.status;

export const SIGNERS_MOST = 10;
/** The letters a message to the others in a request has at most. */
export const MESSAGE_MOST = 5000;
export const FIELDS_MOST = 200;

async function call<T>(id: string, method: string, does = "", body?: unknown): Promise<T> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}/signature${does}`, {
    method, headers: body === undefined ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body),
  });
  return answer<T>(response);
}

/** A request as the screen asks it: its title's picture and the computer's zone are put in as it goes. */
export type Asked = Omit<SignatureAsk, "zoneMinutes" | "titlePicture">;

/** What a PDF's address asks its window to begin with: asking for signatures, or how those asked stand. */
export const ASK_SIGNATURES = "requestEsignature";
export const VIEW_SIGNATURES = "viewEsignature";

export const signaturesApi = {
  get: (id: string) => call<Signature>(id, "GET"),
  savePlaces: (id: string, places: Places) => call<Signature>(id, "PUT", "", places satisfies SignaturePlaces),
  request: (id: string, asked: Asked) =>
    call<Signature>(id, "POST", ":request", { ...asked, zoneMinutes: zone(), titlePicture: pictureOf(asked.title, TITLE_WIDE) } satisfies SignatureAsk),
  sign: (id: string, given: Omit<SignatureGiven, "pictures" | "zoneMinutes">) => {
    const texts = Object.fromEntries(Object.entries(given.texts).map(([field, text]) => [field, line(text)]));
    const words = { ...given, name: line(given.name), signature: written(given.signature), initials: written(given.initials), texts };
    const pictures: Record<string, string> = {};
    for (const text of [words.name, words.signature?.text, words.initials?.text, ...Object.values(texts)]) {
      const picture = text && pictureOf(text);
      if (text && picture) pictures[text] = picture;
    }
    return call<Signature>(id, "POST", ":sign", { ...words, pictures, zoneMinutes: zone() } satisfies SignatureGiven);
  },
  decline: (id: string) => call<Signature>(id, "POST", ":decline", {}),
  cancel: (id: string, message: string) => call<Signature>(id, "POST", ":cancel", { message } satisfies SignatureCancel),
  /** Has the server ready for the request, or the signature, this screen likely ends with: what it works on PDFs with takes long to start the first time. */
  ready: () => void fetchSignedIn("/drive/v3/signatures/ready").catch(() => undefined),
  /** A name as a hand writes it, as the signed file has it. */
  write: async (text: string) => answer<SignatureWriting>(await fetchSignedIn(`/drive/v3/signatures/handwriting?${new URLSearchParams({ text })}`)),
};

/** Words as the server keeps them, by which it finds their picture: on one line, a space between two. */
const line = (text: string) => text.trim().replace(/\s+/gu, " ");
const written = (mark?: Mark): Mark | undefined => mark && (mark.text ? { ...mark, text: line(mark.text) } : mark);

/** This computer's minutes ahead of UTC. */
const zone = () => -new Date().getTimezoneOffset();

/** A picture of a line of words: how tall its letters are drawn, how wide it may be, and the bytes a server takes of one. */
const PICTURE = { size: 64, wide: 4000, most: 200 * 1024 };

/** How wide a title's picture is where the page that tells who signed has room for no more. */
const TITLE_WIDE = 2400;

/**
 * A text as a PNG, in base64, for the signed PDF where its own letters lack
 * one of the text's — a rarer character, an emoji; nothing for a text of
 * Korean, Latin and kana, which it has. The whole text is in it, in smaller
 * letters where it is long; one to be cut ends in "…" instead at that width.
 */
export function pictureOf(text: string, cutAt?: number): string | undefined {
  if (/^[ -~\u00a0-\u00ff가-힣\u3040-\u30ff]*$/u.test(text)) return undefined;
  const canvas = document.createElement("canvas");
  const pen = canvas.getContext("2d");
  if (!pen) return undefined;
  const face = (size: number) => `${size}px "Leafen UI", "Noto Sans KR", sans-serif`;
  const wide = (words: string) => pen.measureText(words).width + 4;
  let size = PICTURE.size;
  pen.font = face(size);
  let words = text;
  if (cutAt && wide(words) > cutAt) {
    const letters = Array.from(new Intl.Segmenter().segment(text), ({ segment }) => segment);
    while (letters.length > 1 && wide(`${letters.join("")}…`) > cutAt) letters.pop();
    words = `${letters.join("")}…`;
  }
  size = Math.min(size, (size * PICTURE.wide) / wide(words));
  for (;;) {
    pen.font = face(size);
    canvas.width = Math.min(PICTURE.wide, Math.ceil(wide(words)));
    canvas.height = Math.ceil(size * 1.45);
    pen.font = face(size);
    pen.textBaseline = "alphabetic";
    pen.fillStyle = getComputedStyle(document.documentElement).getPropertyValue("--signed-ink") || "black";
    pen.fillText(words, 2, size * 1.12);
    const picture = canvas.toDataURL("image/png").split(",")[1];
    // Emoji take the most bytes.
    if (picture.length * 0.75 <= PICTURE.most || size < 8) return picture;
    size *= 0.75;
  }
}

/** A signer's colour, the same on every page as the paper is. */
export const colourOf = (signer: number): string => `var(--signer-${(signer % SIGNERS_MOST) + 1})`;

/** The page the fields of a place are set on, 126 by 31 at a page 800 wide. */
export const FIELD_SIZE = { width: 126, height: 31 };
