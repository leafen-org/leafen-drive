// Whether the person has a shared drive at all: what offers one to pick asks it
// first, so that it offers nothing where there is none.
import { useEffect, useState } from "react";
import { api } from "../api";
import { knownDrives } from "../files/listShown";
import { useDrive } from "../state";

/** As the server last said, for the next page that asks. */
let said: boolean | undefined;

/** Whether the person has a shared drive, one of those they hid too; false till it is known. */
export function useAnyDrive(): boolean {
  const { tick, aside } = useDrive();
  const [any, setAny] = useState(said ?? knownDrives.size > 0);
  useEffect(() => {
    let live = true;
    api.drives("", undefined, 1).then(({ drives }) => {
      said = drives.length > 0;
      if (live) setAny(said);
    }, () => undefined);
    return () => {
      live = false;
    };
  }, [tick, aside]);
  return any;
}
