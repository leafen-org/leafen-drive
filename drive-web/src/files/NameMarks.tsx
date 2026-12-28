// What stands after an item's name in a row of any list: its labels, its star,
// that it is in a shared drive, shared or locked, and that it is on this
// device — small and grey, as they say less than the name (styles-lists.css).
import type { DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { FileLabels } from "../labels/chips";
import { OnDevice } from "../offline/OfflineStatus";

/** `inDrive`: whether a list says which of its items are in shared drives; `alone`, that its being shared goes unsaid there. */
export function NameMarks({ file, inDrive = false }: { file: DriveFile; inDrive?: boolean | "alone" }) {
  return (
    <>
      {file.labelInfo && <FileLabels file={file} />}
      {file.starred && <span className="row-mark"><Icon name="star" size={14} filled label={t("nav.starred")} /></span>}
      {inDrive && <span className="row-mark" data-tip={t("row.sharedDriveMark")}><Icon name="sharedDrive" size={16} label={t("row.sharedDriveMark")} /></span>}
      {file.shared && inDrive !== "alone" && !file.mimeType.endsWith(".folder") && <span className="row-mark" data-tip={t("row.shared")}><Icon name="people" size={16} label={t("row.shared")} /></span>}
      {file.contentRestrictions?.some((restriction) => restriction.readOnly) && <span className="row-mark"><Icon name="lock" size={16.6} label={t("keep.lockedMark")} /></span>}
      <OnDevice file={file} />
    </>
  );
}
