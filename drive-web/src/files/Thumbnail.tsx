// A file's picture where a list or the details pane shows it large: the
// drive's small picture of it, or its kind's icon where there is none, or
// until one that is late comes (latePicture.ts).
import { useRef, type SyntheticEvent } from "react";
import { api, type DriveFile } from "../api";
import { useLatePicture } from "@leafen/shared-web/latePicture";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { pictureClass, pictureIsPhoto, shownKind } from "../format";
import { KindIcon } from "../icons";
import { outOfReach } from "./following";
import { useUnseenPicture } from "./unseenPictures";

/** Where a picture is shown from: its address is the server's own, whole for other programs, and the screens keep its path. */
export const pictureAt = (link: string | undefined) => (link ? serverPath(new URL(link, window.location.origin).pathname) : undefined);

/** Reads a file for its picture's address, which lapsed: none where it is out of the person's reach by now. */
export const pictureAgain = (reading: Promise<DriveFile>): Promise<string | undefined> => reading.then(
  (file) => pictureAt(file.thumbnailLink),
  (error: unknown) => {
    if (outOfReach(error)) return undefined;
    throw error;
  },
);

export function Thumbnail({ file, size }: { file: DriveFile; size: number }) {
  const place = useRef<HTMLSpanElement>(null);
  const drawn = useUnseenPicture(file, place);
  const address = pictureAt(file.hasThumbnail ? file.thumbnailLink : drawn);
  const picture = useLatePicture(address, place, () => pictureAgain(api.oneOf(file.id)));
  if (!address || picture.state !== "shown") {
    return (
      <span className="thumbnail-kind" ref={place}>
        <KindIcon kind={shownKind(file)} color={file.folderColorRgb} size={size} shared={file.shared} limited={file.inheritedPermissionsDisabled} />
      </span>
    );
  }
  // One of another item is drawn anew: the picture before it doesn't stand under its name till its own comes.
  return <SmallPicture key={`${file.id} ${picture.times}`} file={file} src={picture.src} onMissed={picture.missed} />;
}

/** The shape of what a card shows of a photo `width` by `height`: it is made just small enough to cover 400 by 380, never larger than it is, and cut to that. */
function cardPart(width: number, height: number): string {
  const scale = Math.min(1, Math.max(400 / width, 380 / height));
  return `${Math.min(400, width * scale)} / ${Math.min(380, height * scale)}`;
}

/** The small picture itself, cut as its place shows one (styles-views.css). */
export function SmallPicture({ file, src, onMissed }: { file: DriveFile; src: string | undefined; onMissed: () => void }) {
  // The picture kept of a photo covers what a card shows of it, or is all of it; a film's may be drawn larger than the film is.
  const measured = ({ currentTarget: picture }: SyntheticEvent<HTMLImageElement>) => {
    const { width, height } = file.videoMediaMetadata ?? {};
    if (pictureIsPhoto(file)) picture.style.setProperty("--card-part", cardPart(width || picture.naturalWidth, height || picture.naturalHeight));
  };
  return <img className={pictureClass(file)} src={src} alt="" loading="lazy" decoding="async" draggable={false} onLoad={measured} onError={onMissed} />;
}
