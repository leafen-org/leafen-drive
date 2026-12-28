// The places the folder picker suggests: those the person last made, opened or
// put something in, the newest first — folders, shared drives by their tops,
// and My Drive where it comes among them. They are read off what the person
// last opened or changed, so what is asked for is as much for someone with ten
// folders as for someone with thousands.
import { useEffect, useState } from "react";
import { api, FOLDER, readAll, type DriveFile } from "../api";

/** How many are shown. */
export const SUGGESTED_MOST = 5;
/** How many are read, so that some gone or not helpful leave as many to show. */
const READ_MOST = 8;
/** How many pages of what the person used are looked through for them: many changes in one folder are one place. */
const PAGES_MOST = 3;

/** How many folders are asked about at once. */
const ASKED_MOST = 50;

/** The folders in some, at any depth, which take none of those moved; none where they can't be read, the move itself saying why then. */
export async function foldersInside(moved: string[]): Promise<Set<string>> {
  const all = new Set<string>();
  for (let at = 0; at < moved.length; at += ASKED_MOST) {
    const some = moved.slice(at, at + ASKED_MOST);
    const read = readAll((token) => api.foldersInside(some, token).then(({ files, nextPageToken }) => ({ items: files, next: nextPageToken })));
    for (const { id } of await read.catch(() => [])) all.add(id);
  }
  return all;
}

/** The places by their IDs, the last one used first; `fits`: whether what is put somewhere may go in a folder. */
async function placesUsed(without: string[], fits: (folder: DriveFile) => boolean): Promise<string[]> {
  const used = new Map<string, string>();
  const use = (id: string | undefined, when: string | undefined) => {
    if (id && when && !without.includes(id) && when > (used.get(id) ?? "")) used.set(id, when);
  };
  let token: string | undefined;
  for (let page = 0; page < PAGES_MOST && used.size < READ_MOST; page++) {
    const { files, nextPageToken } = await api.usedByMe(token);
    for (const file of files) {
      const folder = file.mimeType === FOLDER;
      // A folder was made, and put where it is, when it was; renamed or shared since, no place was used.
      const put = file.modifiedByMeTime && (folder ? file.createdTime : file.modifiedByMeTime);
      if (folder && fits(file)) [put, file.viewedByMeTime].forEach((when) => use(file.id, when));
      use(file.parents?.[0], put);
    }
    // Past what they used come the items they never did.
    const last = files[files.length - 1];
    token = last?.viewedByMeTime || last?.modifiedByMeTime ? nextPageToken : undefined;
    if (!token) break;
  }
  return [...used].sort(([, one], [, other]) => (one < other ? 1 : one > other ? -1 : 0)).slice(0, READ_MOST).map(([id]) => id);
}

/** What is suggested, but for the places in `without` and `inside` and what doesn't fit; My Drive last where it isn't among them, null until read. */
export function useSuggestedPlaces(without: string[], inside: Promise<Set<string>>, fits: (folder: DriveFile) => boolean, root: string, fail: (error: unknown) => void): DriveFile[] | null {
  const [places, setPlaces] = useState<DriveFile[] | null>(null);
  const key = without.join(" ");
  useEffect(() => {
    let live = true;
    (async () => {
      const ids = await placesUsed([...key.split(" "), ...(await inside)], fits);
      if (!ids.includes(root) && !key.split(" ").includes(root)) ids.push(root);
      // One gone from the person's reach meanwhile is left out.
      const read = await Promise.all(ids.map((id) => api.oneOf(id).catch(() => null)));
      if (live) setPlaces(read.filter((place): place is DriveFile => place !== null && place.mimeType === FOLDER && !place.trashed && fits(place)));
    })().catch((error: unknown) => live && (setPlaces([]), fail(error)));
    return () => {
      live = false;
    };
    // What fails is told, and what fits asked, as the dialog opened.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, root]);
  return places;
}
