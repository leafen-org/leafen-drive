// A preview that couldn't reach the server: it is tried again by itself, at
// once as the server is said to be back, and then less and less often till it
// answers. A line that comes back often fails the first thing asked of it.
import { useEffect, useRef, useState } from "react";
import { hearServer } from "@leafen/shared-web/openOnServer";
import { useOffline } from "../offline/offline";
import type { Failure } from "./viewer";

const FIRST_MS = 2000;
const MOST_MS = 30_000;
/** How often what is in a file is asked for again, where the file itself answers: it may be long, and break off each time. */
const CONTENT_MOST = 5;

/** How many times `id` was tried again after it `failed` for the server's not being reached; `had`, whether what the file is is known. */
export function useTriedAgain(id: string, failed: Failure | null, had: boolean): number {
  const { away } = useOffline();
  const [times, setTimes] = useState(0);
  const tried = useRef(0);
  useEffect(() => void (tried.current = 0), [id, away]);
  useEffect(() => {
    if (!failed?.away || away || (had && tried.current >= CONTENT_MOST)) return;
    const after = tried.current ? Math.min(MOST_MS, FIRST_MS * 2 ** (tried.current - 1)) : 0;
    const timer = window.setTimeout(() => {
      tried.current += 1;
      setTimes((now) => now + 1);
    }, after);
    return () => window.clearTimeout(timer);
  }, [away, failed, had]);
  return times;
}

/**
 * How many times the page was shown again after a while away, for what shows a file to read it again on: what a data
 * protection rule came to keep in it is among the drive's changes only of a file opened lately.
 */
export function useShownAgain(): number {
  const [times, setTimes] = useState(0);
  useEffect(() => hearServer("drive", (why) => why === "opened" && setTimes((now) => now + 1)), []);
  return times;
}
