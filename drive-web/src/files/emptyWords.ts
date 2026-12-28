// What an empty place asks for: files dropped there or made with "New". A
// finger drops none, and on a phone "New" is behind the head's menu, so there
// the words say what can be done with one.
import { t, type MessageKey } from "../i18n";
import { useDrive, useFinger, usePlacesFolded } from "../state";

const titles = new Set<MessageKey>(["empty.folder.title", "drives.emptyDriveTitle"]);
const bodies = new Set<MessageKey>(["empty.folder.body", "drives.emptyDriveBody", "empty.myDrive.body"]);

/** Says an empty place's title or body as whoever reads it can follow it. */
export function useEmptyWords(): (key: MessageKey) => string {
  const finger = useFinger();
  const folded = usePlacesFolded(useDrive().detailsOpen);
  return (key) => t(!finger ? key : titles.has(key) ? "empty.byFinger.title" : bodies.has(key) ? (folded ? "empty.byFinger.inMenu" : "empty.byFinger.new") : key);
}
