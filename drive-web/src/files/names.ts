// The names of the folders and shared drives a list's items are in, for the
// location column and a shared drive's items' owner column: each asked for once
// while the list is up, the folders' only where the list says where its items
// are.
import { startTransition, useEffect, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { t } from "../i18n";
import { appPlaceOf } from "./appPlaces";
import { knowFolders } from "./shown";

export function useNames(files: DriveFile[] | null, rootId: string, located = true): Map<string, string> {
  const [names, setNames] = useState<Map<string, string>>(new Map());
  const asked = useRef(new Set<string>());
  useEffect(() => {
    const wanted = new Set<string>();
    for (const file of files ?? []) {
      const parent = file.parents?.[0];
      if (located && parent && parent !== rootId) wanted.add(parent);
      if (file.driveId) wanted.add(file.driveId);
    }
    const fresh = [...wanted].filter((id) => !asked.current.has(id));
    if (!fresh.length) return;
    fresh.forEach((id) => asked.current.add(id));
    // Kept whatever the list does meanwhile: each is asked for only once.
    void Promise.all(fresh.map((id) => api.oneOf(id).then((folder) => (knowFolders([folder]), [id, folder.name] as const), () => null))).then((found) => {
      // Each row they name is drawn again, a long list's in pieces a press meanwhile goes before.
      startTransition(() =>
        setNames((now) => {
          const next = new Map(now);
          for (const entry of found) if (entry) next.set(entry[0], entry[1]);
          return next;
        }),
      );
    });
  }, [files, rootId, located]);
  return names;
}

/**
 * Where a list says an item is: the folder or the shared drive it is in, by its name once that is read. One in no folder the person
 * sees is where its place's button goes: a file of their own in My Drive, which lists it, any other in Shared with me — one shared
 * with them out of a shared drive that isn't theirs too.
 */
export function placeName(file: DriveFile, names: Map<string, string>, rootId: string): string {
  const parent = file.parents?.[0], app = appPlaceOf(file);
  if (parent === rootId) return t("nav.myDrive");
  if (parent || app) return names.get(parent ?? "") ?? app?.name ?? "";
  return t(file.ownedByMe ? "nav.myDrive" : "nav.sharedWithMe");
}
