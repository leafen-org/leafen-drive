// The pictures the browser draws from what it has at hand: of a file it
// uploads, from the file itself, and of one it previews, from what the
// preview drew (pictureDrawing.ts). One at a time, and never in the way:
// without one, the kind's icon stands. A file that came some other way is
// drawn as a list shows it (unseenPictures.ts).
import { readShownText } from "@leafen/shared-web/readText";
import type { DriveFile } from "../api";
import { personNow } from "../asPerson";
import { openPdf, type PdfDocument } from "../preview/pdf";
import { firstScene, give, isFilm, isPicture, isText, ofFilm, ofPdf, ofPicture, ofText, pictureFrom, TEXT_DRAWN } from "./pictureDrawing";
import { drawUploaded, lacksPicture, showDrawn, versionOf } from "./unseenPictures";

const PDF_MOST = 60 << 20;
const SHOWN_WAIT = 10_000;

let line: Promise<void> = Promise.resolve();
/** In its turn, as who is signed in as it joins the line (asPerson.ts). */
const inLine = (work: (person: string) => Promise<void>) => {
  const person = personNow();
  line = line.then(() => work(person)).catch(() => undefined);
};

/** Draws the picture of a file just uploaded from the file itself; then `given` is told. */
export function pictureOfUpload(source: File, made: DriveFile, given: () => void): void {
  if (!lacksPicture(made)) return;
  const type = made.mimeType.split(";")[0];
  if (type === "application/pdf" && source.size <= PDF_MOST) {
    inLine(async (person) => {
      const { document, close } = await openPdf({ data: new Uint8Array(await source.arrayBuffer()) });
      try {
        await give(person, made, await ofPdf(document));
      } finally {
        close();
      }
      given();
    });
  } else if (isFilm(type) || isPicture(type)) {
    inLine(async (person) => {
      const address = URL.createObjectURL(new Blob([source], { type }));
      try {
        await give(person, made, await (isFilm(type) ? firstScene(address, SHOWN_WAIT) : pictureFrom(address, type, SHOWN_WAIT)));
      } finally {
        URL.revokeObjectURL(address);
      }
      given();
    });
  } else if (isText(type)) {
    inLine(async (person) => {
      const start = new Uint8Array(await source.slice(0, TEXT_DRAWN).arrayBuffer());
      await give(person, made, ofText(readShownText(start, source.size > TEXT_DRAWN).text));
      given();
    });
  } else drawUploaded(made);
}

/** The versions a preview gave their picture: once for a file while the preview stays open on it. */
const previewed = new Set<string>();

/** Gives a file previewed the picture it lacks, from what the preview drew; the lists that show the file show it then. */
export function pictureOfPreview(file: DriveFile, shown: { pdf: PdfDocument } | { film: HTMLVideoElement } | { text: string } | { picture: HTMLImageElement }): void {
  if (!lacksPicture(file) || previewed.has(versionOf(file))) return;
  if ("text" in shown && !isText(file.mimeType) || "picture" in shown && !isPicture(file.mimeType)) return;
  previewed.add(versionOf(file));
  // A film's scene and a picture are taken at once: their preview may be closed by the time their turn comes.
  const scene = "film" in shown ? ofFilm(shown.film) : "picture" in shown ? ofPicture(shown.picture, file.mimeType) : null;
  inLine(async (person) => {
    if (await give(person, file, "pdf" in shown ? await ofPdf(shown.pdf) : "text" in shown ? ofText(shown.text) : scene)) await showDrawn(file.id);
  });
}
