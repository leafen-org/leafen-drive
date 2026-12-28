// The preview's print: the file as it is shown (print.ts), and a word that it is being made ready, from the press till the
// browser's window comes: a long presentation's slides are all drawn first, which can take seconds.
import { useState, type ReactNode } from "react";
import type { DriveFile } from "../api";
import { t } from "../i18n";
import type { Shown } from "./kinds";
import { printFile } from "./print";

/** Prints `file` (null where there is nothing to print), telling what went wrong; and what the screen shows meanwhile. */
export function usePrinting(file: DriveFile | null, shown: Shown, fail: (error: unknown) => void): [print: () => void, said: ReactNode] {
  const [waits, setWaits] = useState(false);
  const print = () => void (file && !waits && printFile(file, shown, setWaits).catch(fail));
  return [print, <div key="printing" className="toasts" role="status">{waits && <div className="toast"><span className="grow">{t("preview.printing")}</span></div>}</div>];
}
