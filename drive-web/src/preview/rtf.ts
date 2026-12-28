// An RTF, which no browser shows: the word processor's engine reads it in a
// frame out of sight and lays it out, its pages drawn from there as a PDF's.
import type { DriveFile } from "../api";
import { askOffice } from "../files/officeOutOfSight";

/** How long it may take: the engine comes first, once a browser. */
const READ_WAIT = 3 * 60_000;

/** The one read last, for its print. */
let last: { of: string; pages: Promise<Uint8Array> } | null = null;

/** Whether a kind of file is one. */
export const isRtf = (type: string): boolean => type === "application/rtf" || type === "text/rtf";

/** Its pages, as a PDF. */
export function rtfPages(file: DriveFile): Promise<Uint8Array> {
  const of = `${file.id} ${file.headRevisionId ?? ""}`;
  if (last?.of === of) return last.pages;
  const pages = askOffice(file, "reading", READ_WAIT).then((said) => {
    if (said?.given && said.pdf) return said.pdf;
    throw new Error("no preview");
  });
  last = { of, pages };
  pages.catch(() => last?.pages === pages && (last = null));
  return pages;
}
