// Opening an item tells the server it was seen (its viewedByMeTime). One
// someone else shared that the person took out of their views, or came to by
// its link, is back in them by it — in Shared with me, dated now, where it was
// shared with them itself, in Recent and in a search — (the server's comeBack).
import { api, type DriveFile } from "../api";
import { appPlaceOf } from "./appPlaces";

/** A file opened to be seen: told each time it is opened. */
export const sawFile = (id: string): void => void api.update(id, { viewedByMeTime: new Date().toISOString() }).catch(() => undefined);

/**
 * A folder opened (the last of the way to it, as far up as the person sees): told as a file is, for the move window's
 * suggestions, Home and the lists by when things were last opened — but My Drive and a shared drive itself, which are
 * places to start from, and an app's folder, which is in no list of the person's.
 */
export function openedFolder(path: DriveFile[]): void {
  const folder = path[path.length - 1];
  if (!folder || folder.id === folder.driveId || appPlaceOf(folder)) return;
  sawFile(folder.id);
}
