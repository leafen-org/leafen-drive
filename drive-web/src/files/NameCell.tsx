// What names an item in a row of a list — its picture, its name and the marks after it —, and how the item is said over its name
// and read out: the same in every list, and in the Activity's lines about one.
import type { PointerEvent, ReactNode } from "react";
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { SHORTCUT, type DriveFile } from "../api";
import { kindName, shownKind } from "../format";
import { t } from "../i18n";
import { KindIcon, rowMarkSize } from "../icons";
import { saidLabels } from "../labels/labelsApi";
import { NameMarks } from "./NameMarks";
import { brokenOf } from "./shortcuts";

/** Whether a list says which of its items are in shared drives; "alone", that their being shared goes unsaid there. */
export type MarksDrives = boolean | "alone";

export const nameTip = (file: DriveFile) => joinSentences([file.name, kindName(shownKind(file)), file.mimeType === SHORTCUT && t("kind.shortcut")]);

/** An item as it is read out: its name and its kind, and what its marks say. */
export const itemSaid = (file: DriveFile, inDrive: MarksDrives = false) =>
  [
    file.name,
    kindName(shownKind(file)),
    file.mimeType === SHORTCUT && t("type.shortcuts"),
    brokenOf(file) && t("row.unavailable"),
    saidLabels(file),
    file.starred && t("nav.starred"),
    inDrive && t("row.inSharedDrive"),
    file.shared && inDrive !== "alone" && t("row.shared"),
    file.contentRestrictions?.some((restriction) => restriction.readOnly) && t("keep.lockedMark"),
  ]
    .filter(Boolean)
    .join(", ");

/** An item's picture as rows and tiles have it. */
export const ItemMark = ({ file, size, shared = file.shared }: { file: DriveFile; size?: number; shared?: boolean }) => (
  <KindIcon kind={shownKind(file)} size={size} color={file.folderColorRgb} shared={shared} limited={file.inheritedPermissionsDisabled} shortcut={file.mimeType === SHORTCUT} />
);

/** An item's name in a row. */
export function NameCell({ file, inDrive, onPoint, onLeave }: { file: DriveFile; inDrive?: MarksDrives; onPoint?: (event: PointerEvent) => void; onLeave?: () => void }) {
  return (
    <Named said={itemSaid(file, inDrive)} tip={nameTip(file)} name={file.name} onPoint={onPoint} onLeave={onLeave} marks={<NameMarks file={file} inDrive={inDrive} />}
      picture={<ItemMark file={file} size={rowMarkSize(shownKind(file))} shared={file.shared && inDrive !== "alone"} />} />
  );
}

/** The cell itself, for a line about no item to pick as well: a picture and the words for it alone. */
export function Named({ picture, name, said, tip, marks, onPoint, onLeave }: {
  picture: ReactNode; name: string; said?: string; tip?: string; marks?: ReactNode; onPoint?: (event: PointerEvent) => void; onLeave?: () => void;
}) {
  return (
    <div className="cell name" role="gridcell" aria-label={said}>
      <span className="icon-hover" onPointerEnter={onPoint} onPointerLeave={onLeave}>{picture}</span>
      <span className="file-name" dir="auto" data-tip={tip}>{name}</span>
      {marks}
    </div>
  );
}
