// Where items may be moved, as the server decides it (its move.go): what is in
// a shared drive leaves it with the drive's managers alone, a folder comes into
// one with them alone, what someone else owns and the person only edits goes
// into one alone, nothing goes where the person adds nothing, and no folder
// into itself. The move window, a drag and a paste ask it here, so each says
// why before anything is asked of the server.
import { ApiError, FOLDER, FOLDER_DEPTH, type DriveFile } from "../api";
import { t } from "../i18n";
import type { NotHere } from "../dialogs/FolderPicker";
import { knownFolders } from "./shown";

/** Whether a folder is one of the items or in one of them, as far up as the screens know the way. */
function within(files: DriveFile[], to: DriveFile): boolean {
  const moved = new Set(files.filter((file) => file.mimeType === FOLDER).map(({ id }) => id));
  let at: DriveFile | undefined = to;
  for (let up = 0; at && moved.size && up <= FOLDER_DEPTH; up += 1) {
    const over: string | undefined = at.parents?.[0];
    if (moved.has(at.id) || (over && moved.has(over))) return true;
    at = over ? knownFolders.get(over) : undefined;
  }
  return false;
}

/** The server's word on a move, where the way up to the folder wasn't known here: what it finds amiss in a folder's is its going into itself. */
export const refusedMove = (file: DriveFile, error: unknown): unknown =>
  file.mimeType === FOLDER && error instanceof ApiError && error.reason === "invalid" ? new ApiError(error.status, "intoItself", "A folder can't be moved into itself or a folder inside it.") : error;

/** Why items can't go into a folder, by the reason refusals.ts has words for; null where they can, or where what the person may do there isn't known. */
export function keptOutOf(files: DriveFile[], to: DriveFile): "intoItself" | "outOfDrive" | "folderIntoDrive" | "onlyIntoDrive" | "addsNothing" | null {
  if (within(files, to)) return "intoItself";
  const across = files.filter((file) => file.driveId !== to.driveId);
  if (across.some((file) => file.driveId && file.capabilities?.canMoveItemOutOfDrive === false)) return "outOfDrive";
  if (!to.driveId && files.some((file) => !file.driveId && file.capabilities?.canMoveItemWithinDrive === false)) return "onlyIntoDrive";
  if (to.capabilities?.canAddChildren === false) return "addsNothing";
  if (to.driveId && to.capabilities?.canAddFolderFromAnotherDrive === false && across.some((file) => file.mimeType === FOLDER)) return "folderIntoDrive";
  return null;
}

const words = { intoItself: "refused.intoItself", outOfDrive: "refused.outOfDrive", folderIntoDrive: "refused.folderIntoDrive", onlyIntoDrive: "refused.onlyIntoDrive", addsNothing: "refused.addsNothing" } as const;

/** What the picker says of a folder that takes nothing of these: a shared drive, or all outside one, is shut; a folder shared to look at is still walked into, as another in it may take them. */
export function notHere(files: DriveFile[], to: DriveFile): NotHere | null {
  const why = keptOutOf(files, to);
  return why && { why: t(words[why]), shut: why !== "addsNothing" || Boolean(to.driveId) };
}
