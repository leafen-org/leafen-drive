import { lazy, Suspense } from "react";
import type { DriveFile } from "../api";

const TakeLink = lazy(() => import("@leafen/shared-web/takeLink").then((module) => ({ default: module.TakeLink })));

/** Lets other Leafens take the files and folders by a link, by the window every service has for it (shared-web takeLink.tsx). */
export function TakeFiles({ files }: { files: DriveFile[] }) {
  return <div className="share-take"><Suspense fallback={null}><TakeLink things={files.map(({ id }) => ({ kind: "drive.files", id }))} /></Suspense></div>;
}
