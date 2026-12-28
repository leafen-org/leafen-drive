// How the preview shows each kind of file, and the tools each has above it.
import { OFFICE_DRAWN_MOST } from "@leafen/shared-web/officeReading";

import type { DriveFile } from "../api";
import { editorKind, useOfficeOff } from "../files/editors";
import { kindOf } from "../format";
import { isRtf } from "./rtf";

export type Shown = "image" | "pdf" | "scan" | "rtf" | "video" | "audio" | "text" | "markdown" | "table" | "archive" | "office" | "sheet" | "framed" | "none";

/** How much of a text file the preview reads (the rest is the download's). */
export const TEXT_MOST = 2 << 20;

/**
 * How a file is shown, "none" for none. With the office off on the server, a Word, Excel or PowerPoint file is drawn by the
 * pages' own preview (FramedView.tsx); a Hangul file, which that doesn't draw, is downloaded.
 */
export function useShownAs(file: DriveFile | null): Shown {
  const officeOff = useOfficeOff();
  return file ? shownAs(file, officeOff) : "none";
}

/** Whether it takes the whole stage, scrolling by itself: a sheet, and what the pages' own preview draws. */
export const fillsStage = (shown: Shown): boolean => shown === "sheet" || shown === "framed";

/** Whether OfficeView draws it. */
export const drawnByOffice = (shown: Shown): boolean => shown === "office" || shown === "sheet" || shown === "framed";

function shownAs(file: DriveFile, officeOff: boolean): Shown {
  const editable = editorKind(file.mimeType);
  if (editable) {
    // An office or Hangul file too large to draw whole in the page is downloaded instead.
    if (Number(file.size ?? 0) > OFFICE_DRAWN_MOST) return "none";
    if (officeOff) return editable === "hwp" ? "none" : "framed";
    return editable === "spreadsheets" ? "sheet" : "office";
  }
  const type = file.mimeType.split(";")[0];
  // A scanner's pages (TIFF), which no browser draws: the server does, one by one (drive/v3/seen_scans.go).
  if (type === "image/tiff") return "scan";
  if (isRtf(type)) return officeOff || Number(file.size ?? 0) > OFFICE_DRAWN_MOST ? "none" : "rtf";
  if (type === "text/csv" || type === "text/tab-separated-values") return "table";
  if (type === "text/markdown" || type === "text/x-markdown") return "markdown";
  switch (kindOf(type)) {
    case "image":
      return "image";
    case "pdf":
      return "pdf";
    case "video":
      return "video";
    case "audio":
      return "audio";
    case "text":
      return "text";
    case "archive":
      return "archive";
  }
  return "none";
}

/** print: "held" stands there and can't be pressed, as whoever made the file holds it back. details: the film's row has its details (ⓘ) where the others have full screen (the player has its own). */
export type Tools = { pages: boolean; print: boolean | "held"; zoom: "steps" | "image" | null; find: boolean; select: "area" | "text" | null; details?: boolean };

/** Whether it is laid out as pages one under another, as a PDF. */
export const paged = (shown: Shown): boolean => shown === "pdf" || shown === "scan" || shown === "rtf";

/** How a file its viewer may not take is shown: what the server draws of it, an office file's pages as a PDF's. */
export const seenAs = (shown: Shown): Shown => (shown === "office" || shown === "sheet" || shown === "framed" ? "pdf" : shown);

/** What can be done with one: nothing that takes its words away. Printing stands there and can't be pressed. */
export function seenTools(shown: Shown): Tools {
  const tools = toolsOf(shown);
  return { ...tools, print: paged(shown), find: false, select: paged(shown) || shown === "image" ? "area" : null };
}

/** What can be done with a file as it is shown. */
export function toolsOf(shown: Shown): Tools {
  switch (shown) {
    case "pdf":
    case "rtf":
    case "office":
      return { pages: true, print: true, zoom: "steps", find: true, select: "text" };
    case "scan":
      return { pages: true, print: true, zoom: "steps", find: false, select: "area" };
    case "sheet":
      // A sheet's cells are looked through (⌘F), each on its own.
      return { pages: false, print: true, zoom: "steps", find: true, select: null };
    case "text":
      // Plain text has no find of its own: ⌘F is the browser's.
      return { pages: false, print: true, zoom: "steps", find: false, select: "text" };
    case "markdown":
      return { pages: false, print: true, zoom: "steps", find: true, select: "text" };
    case "table":
      return { pages: false, print: true, zoom: "steps", find: true, select: null };
    case "image":
      return { pages: false, print: true, zoom: "image", find: false, select: "area" };
  }
  return { pages: false, print: false, zoom: null, find: false, select: null, details: shown === "video" };
}

/** When a file's words are looked for: as they are typed, or, in what the office draws as pages, once asked (FindBar.tsx). */
export const findStarts = (shown: Shown): "typed" | "asked" => (shown === "office" ? "asked" : "typed");

/** A page's width at 100%. */
export const PAGE_WIDTH = 800;
/**
 * The room a file's pages keep beside them in the preview, both sides together (the scroll bar's place kept too): 24 each
 * side of an Office file's, 8 before and 24 after a PDF's; the others' 16 each side.
 */
export const gutterOf = (shown: Shown) => (shown === "office" ? 48 : 32);
/** The size, in percent, at which a page is as wide as the room it has. */
export const fitOf = (width: number) => Math.max(25, (width / PAGE_WIDTH) * 100);
/** The window under which a page starts as wide as its room. */
const FITTED_UNDER = 780;
/**
 * Whether a page starts as wide as the room. An Office file's and a PDF's only in a window narrower than that, whatever
 * they take of it — in a wider one at 100%, the window scrolling sideways to the rest —; the others' wherever the page
 * is wider than the room; a sheet, which is no page, never. stage is as wide as the window with its scroll bar, width
 * what is left for the page.
 */
export const startsFitted = (shown: Shown, tools: Tools, stage: number, width: number) =>
  tools.zoom === "steps" && shown !== "sheet" && (shown === "office" || paged(shown) ? stage < FITTED_UNDER : width < PAGE_WIDTH);

/**
 * How wide a picture's frame is, of the room there is: 24 each side of it and the scroll bar's place, and the comments' room
 * (taken) where that leaves the picture as much; in a narrower window they go past its end, as past a page's.
 */
export const frameOf = (width: number, taken: number) => width - 16 - (width - 16 - taken >= taken ? taken : 0);

type Size = { width: number; height: number };
/** How large a picture is drawn: whole in its frame, no larger than it is, and then by the zoom. */
export function drawnSize(natural: Size, frame: Size, zoom: number): Size {
  const width = Math.max(1, (natural.width * Math.min(1, frame.width / natural.width, frame.height / natural.height) * zoom) / 100);
  return { width, height: width * (natural.height / natural.width) };
}
/**
 * How much stands before a picture for the scroll bar's place kept after it, so that it is in the middle of the window and
 * not of what that leaves: none where it is taller than its frame, and the bar is there.
 */
export const barOf = (room: Size & { stage: number }, natural: Size | null, frame: Size, zoom: number) =>
  natural && drawnSize(natural, frame, zoom).height < frame.height + 1 ? Math.max(0, room.stage - room.width - gutterOf("image")) : 0;

/** The room a PDF's pages shown small take beside it. */
export const THUMBS_WIDTH = 188;
/**
 * Whether a PDF's small pages open beside it by themselves: where its pages at 100% still have their room beside them, the
 * window not scrolling sideways. width is the room left for a page, taken what else stands there.
 */
export const thumbsFit = (width: number, taken = 0) => width - taken - THUMBS_WIDTH >= PAGE_WIDTH;

export const ZOOM_STEPS = [50, 75, 100, 125, 150, 200];
const IMAGE_STEPS = [100, 125, 150, 200, 300, 400, 600, 800];

/** The zoom after (or before) one, among the steps its kind has. */
export function nextZoom(zoom: number, by: 1 | -1, image: boolean): number {
  const steps = image ? IMAGE_STEPS : ZOOM_STEPS;
  if (by > 0) return steps.find((step) => step > zoom) ?? steps[steps.length - 1];
  return [...steps].reverse().find((step) => step < zoom) ?? steps[0];
}
