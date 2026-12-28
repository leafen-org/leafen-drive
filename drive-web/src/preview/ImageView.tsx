// A picture, whole in the preview's frame; larger by the zoom, then moved
// about by dragging. A phone's photo the browser doesn't show is drawn of its
// content (files/heic.ts).
import { useLayoutEffect, useEffect, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { drawHeic, isHeic } from "../files/heic";
import { pictureOfPreview } from "../files/pictures";
import { drawnSize } from "./kinds";
import { onlySeen, seenPicture } from "./seen";
import { failureOf, type ViewerProps } from "./viewer";

type Size = { width: number; height: number };

/** How long a side of a phone's photo is drawn at most: the usual photo's own. */
const PHOTO_MOST = 4096;

/** A phone's photo as a picture any browser shows, at an address of this page's; it fails where the browser can't read it. */
async function photoOf(file: DriveFile, signal: AbortSignal): Promise<string> {
  const drawn = await drawHeic(await api.content(file.id, signal), PHOTO_MOST);
  const made = drawn && (await new Promise<Blob | null>((done) => drawn.toBlob(done, "image/jpeg", 0.92)));
  if (!made) throw new Error("no preview");
  return URL.createObjectURL(made);
}

export function ImageView({ file, zoom, onDrawn, onFailed, onNatural, room }: ViewerProps & { room: Size; onNatural?: (size: Size) => void }) {
  const [address, setAddress] = useState<string | null>(null);
  const [size, setSize] = useState<{ width: number; height: number } | null>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  const missed = useRef(() => undefined as void);
  useEffect(() => {
    let live = true;
    setAddress(null);
    setSize(null);
    let drawn = "";
    const reading = new AbortController();
    const show = (coming: Promise<string>) => coming.then(
      (found) => {
        if (found.startsWith("blob:")) drawn = found;
        if (live) setAddress(found);
        else if (drawn) URL.revokeObjectURL(drawn);
      },
      (error: unknown) => live && tell.current.onFailed(failureOf(error)),
    );
    // Not one the browser shows: a phone's photo is drawn once in its place, and any other has no preview.
    missed.current = () => (drawn || !isHeic(file.mimeType) ? tell.current.onFailed() : void show(photoOf(file, reading.signal)));
    void show(onlySeen(file) ? seenPicture(file) : api.contentLink(file.id));
    return () => {
      live = false;
      reading.abort();
      if (drawn) URL.revokeObjectURL(drawn);
    };
  }, [file.id, file.headRevisionId]);
  const shown = size ? drawnSize(size, room, zoom) : null;
  useLayoutEffect(() => {
    if (size) tell.current.onDrawn();
  }, [size, shown?.width]);
  if (!address) return null;
  return (
    <img
      className="pv-image"
      data-page={0}
      src={address}
      alt={file.name}
      draggable={false}
      style={shown ?? { visibility: "hidden" }}
      onLoad={(event) => {
        // A drawing that names no size of its own is shown at the frame's.
        const { naturalWidth, naturalHeight } = event.currentTarget;
        const natural = naturalWidth && naturalHeight ? { width: naturalWidth, height: naturalHeight } : { width: room.width, height: room.height };
        setSize(natural);
        onNatural?.(natural);
        pictureOfPreview(file, { picture: event.currentTarget });
      }}
      onError={() => missed.current()}
    />
  );
}
