// The small picture a browser draws of a file and gives the drive with it,
// as Google's API takes one (contentHints.thumbnail): a PDF's first page, a
// film's first scene, a text's first lines, or a picture of a kind the server
// doesn't read — an SVG, an icon, an AVIF. The server draws the other pictures,
// and PDFs, alone.
import { forPlayer } from "@leafen/shared-web/forPlayer";
import { api, type DriveFile } from "../api";
import { drawPage, type PdfDocument } from "../preview/pdf";
import { decodesHeic, drawHeic, isHeic } from "./heic";

const WIDTH = 560;
/** As much of a page as is drawn, from its top. */
const HEIGHT = 560;
/** What a picture covers beside its width, as the server's own do (drive/thumbs). */
const COVER = 424;
const LONGEST = WIDTH * 2;
/** How much of a text its picture is drawn from. */
export const TEXT_DRAWN = 20_000;

/** A text whose first lines are its picture, by its type. */
export const isText = (mimeType: string) => {
  const type = mimeType.split(";")[0];
  return (/^text\//.test(type) && !/^text\/(tab-separated-values|markdown|x-markdown)$/.test(type)) || /^application\/(json|xml|javascript|x-sh|x-yaml|yaml|toml)$/.test(type);
};
export const isFilm = (mimeType: string) => mimeType.startsWith("video/");
/** A picture the server doesn't draw (drive/thumbs): the browser does where it can show it. */
export const isPicture = (mimeType: string) => /^image\/(?!(png|apng|jpe?g|gif|webp|bmp|x-ms-bmp|tiff)$)/.test(mimeType.split(";")[0].toLowerCase());

function page(height = HEIGHT, width = WIDTH): { canvas: HTMLCanvasElement; context: CanvasRenderingContext2D } {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext("2d")!;
  context.fillStyle = "white"; // check-colors: data — the paper a file's own page is drawn on
  context.fillRect(0, 0, canvas.width, canvas.height);
  return { canvas, context };
}

export async function ofPdf(document: PdfDocument): Promise<HTMLCanvasElement> {
  const first = await document.getPage(1);
  const whole = globalThis.document.createElement("canvas");
  await drawPage(first, whole, WIDTH, 1);
  const { canvas, context } = page(Math.min(HEIGHT, whole.height));
  context.drawImage(whole, 0, 0);
  return canvas;
}

/** The scene a film stands at, null for one with none, as a sound's. */
export function ofFilm(film: HTMLVideoElement): HTMLCanvasElement | null {
  return covering(film, film.videoWidth, film.videoHeight);
}

/** A picture `across` by `down`, whole, large enough to cover what the server keeps of one, and no larger than it is unless its lines are drawn at any size; null for none. */
function covering(picture: CanvasImageSource, across: number, down: number, anySize = false): HTMLCanvasElement | null {
  if (!across || !down) return null;
  const cover = Math.max(WIDTH / across, COVER / down);
  const scale = Math.min(anySize ? cover : Math.min(1, cover), LONGEST / Math.max(across, down));
  const { canvas, context } = page(Math.max(1, Math.round(down * scale)), Math.max(1, Math.round(across * scale)));
  context.drawImage(picture, 0, 0, canvas.width, canvas.height);
  return canvas;
}

/** The first scene of the film at an address, read no further than that; it fails for one that hasn't come within `wait` milliseconds or isn't one the browser plays. */
export async function firstScene(address: string, wait: number): Promise<HTMLCanvasElement | null> {
  const film = document.createElement("video"), playable = await forPlayer(address);
  try {
    await new Promise<void>((ready, failed) => {
      const late = window.setTimeout(() => failed(new Error("late")), wait);
      film.onloadeddata = () => (window.clearTimeout(late), ready());
      film.onerror = () => (window.clearTimeout(late), failed(new Error("not a film it plays")));
      film.muted = true;
      film.preload = "auto";
      film.src = playable;
    });
    return ofFilm(film);
  } finally {
    film.removeAttribute("src");
    film.load();
  }
}

/** A picture as the browser shows it: a drawing's lines are drawn at any size. */
export function ofPicture(picture: HTMLImageElement | HTMLCanvasElement, mimeType: string): HTMLCanvasElement | null {
  const [across, down] = "naturalWidth" in picture ? [picture.naturalWidth, picture.naturalHeight] : [picture.width, picture.height];
  return covering(picture, across, down, mimeType.startsWith("image/svg"));
}

/** The picture at an address, shown as an <img> shows one, so that nothing written in it runs, or a phone's photo decoded (heic.ts); it fails for one the browser doesn't show. */
export async function pictureFrom(address: string, mimeType: string, wait: number): Promise<HTMLCanvasElement | null> {
  const picture = new Image();
  try {
    await new Promise<void>((ready, failed) => {
      const late = window.setTimeout(() => failed(new Error("late")), wait);
      picture.onload = () => (window.clearTimeout(late), ready());
      picture.onerror = () => (window.clearTimeout(late), failed(new Error("not a picture it shows")));
      picture.src = address;
    });
    return ofPicture(picture, mimeType);
  } catch (error) {
    if (!isHeic(mimeType) || !(await decodesHeic())) throw error;
    const drawn = await drawHeic(new Uint8Array(await (await fetch(address)).arrayBuffer()), LONGEST);
    return drawn && ofPicture(drawn, mimeType);
  } finally {
    picture.removeAttribute("src");
  }
}

/** A text as small as a file's picture shows it: its first lines on a page. */
export function ofText(text: string): HTMLCanvasElement {
  const { canvas, context } = page();
  context.fillStyle = "black"; // check-colors: data — ink on the file's own page
  context.font = '7px "Courier New", monospace';
  text.slice(0, TEXT_DRAWN).split(/\r\n?|\n/).slice(0, Math.floor(HEIGHT / 8.4)).forEach((line, index) => context.fillText(line.replace(/\t/g, "    ").slice(0, 200), 10, 17 + index * 8.4));
  return canvas;
}

/** Gives a file its picture, as who it was drawn for; whether there was one to give. */
export async function give(person: string, file: DriveFile, canvas: HTMLCanvasElement | null): Promise<boolean> {
  const image = canvas?.toDataURL("image/jpeg", 0.85).split(",")[1];
  if (image) await api.givePicture(file.id, image, person);
  return Boolean(image);
}
