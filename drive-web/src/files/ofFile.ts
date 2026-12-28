// What the server keeps of a file beside its own facts — its approvals, its
// signatures, its comments, who has access to it — as an open screen shows
// it: read as it is first shown, and again each time the file is said to have
// changed (following.ts), whoever changed it and on whatever screen, and after
// what is done here. The lists and the preview put the file's own facts and
// its content in place by themselves; what stands beside them is read by this
// alone, so that a screen left open never shows the file as it is now with
// what stood beside it as it was.
import { useCallback, useEffect, useRef, useState } from "react";
import { useDriveIfAny } from "../state";
import { outOfReach, useNewsOf } from "./following";

export type OfFile<T> = {
  /** What was read last of the file shown, null till it is; none of the file shown before it. */
  now: T | null;
  /** Reads it again; done once that shows. */
  again: () => Promise<void>;
  /** Shows what an action answered, till it is next read. */
  put: (now: T) => void;
};

/**
 * What `read` reads of a file, kept up; nothing for no file. `none` is shown for what couldn't be read at first, or
 * isn't the person's to have any more, and `failed` told why; read again and not come, what was read before stays.
 */
export function useOfFile<T>(id: string | undefined, read: (id: string) => Promise<T>, none?: T, failed?: (error: unknown) => void): OfFile<T> {
  const [held, setHeld] = useState<{ id: string; now: T } | null>(null);
  // Answers may come out of turn: one asked for before what shows is let go.
  const turn = useRef({ asked: 0, shown: 0 });
  const latest = useRef({ id, read, none, failed, held });
  latest.current = { id, read, none, failed, held };
  const show = useCallback((of: string, at: number, now: T | undefined): boolean => {
    if (latest.current.id !== of || at < turn.current.shown) return false;
    turn.current.shown = at;
    setHeld(now === undefined ? null : { id: of, now });
    return true;
  }, []);
  const again = useCallback(async () => {
    const { id: of, read: ask } = latest.current;
    if (!of) return;
    const at = ++turn.current.asked;
    try {
      show(of, at, await ask(of));
    } catch (error) {
      if (latest.current.held?.id === of && !outOfReach(error)) return;
      if (show(of, at, latest.current.none)) latest.current.failed?.(error);
    }
  }, [show]);
  const put = useCallback((now: T) => void (latest.current.id && show(latest.current.id, ++turn.current.asked, now)), [show]);
  const news = useNewsOf(id);
  const tick = useDriveIfAny()?.tick;
  useEffect(() => void again(), [id, news, tick, again]);
  return { now: id && held?.id === id ? held.now : null, again, put };
}
