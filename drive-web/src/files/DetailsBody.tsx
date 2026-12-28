// The details of an item, under the pane's tabs: its picture and its
// description, who has access and what limits the person, its labels and its
// facts. Of a shortcut they are those of the item it points to, as far as the
// person may open it, and the shortcut's own come after them.
import { Fragment, useRef, useState } from "react";
import { holdsTab, losesTab } from "@leafen/shared-web/tabRest";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { LabelSection } from "../labels/LabelSection";
import { heldByNone, KeyboardInPlace } from "../shell/keyboardPlace";
import { useDrive } from "../state";
import { appManages, appPlaceOf } from "./appPlaces";
import { DescriptionEditor } from "./DescriptionEditor";
import { plainLines, wordsOf, type DescriptionLine } from "./descriptionLines";
import { DescriptionShown } from "./DescriptionShown";
import { ItemLimits, Part, SharingParts } from "./DetailParts";
import { eachShown } from "./doing";
import { ItemFacts } from "./ItemFacts";
import { ShortcutPart, useTarget } from "./ShortcutPart";
import { brokenOf, likeFolder } from "./shortcuts";
import { Thumbnail } from "./Thumbnail";
import { VideoOpened } from "./VideoOpened";

/** `was`: the lines as they were when it was begun; `back`, it was left for another item and come back to. */
type Draft = { file: DriveFile; lines: DescriptionLine[]; was: string; back?: boolean };
/** The descriptions being written, by the item each is of: putting the pane away, or going on to another item, leaves one for when its item is shown again. */
const drafts = new Map<string, Draft>();
const written = (draft: Draft) => JSON.stringify(draft.lines) !== draft.was;
// They are in this page alone: its tab in the Leafen app's window doesn't rest over them.
holdsTab(() => drafts.size > 0);
// Closed, they go: asked about once one isn't what its item had.
losesTab(() => [...drafts.values()].some(written));

const linesOf = (file: DriveFile) => file.leafenDescription ?? plainLines(file.description ?? "");
/** The one being written of those an item's details show: its own, or that of what it points to. */
const draftOf = (file: DriveFile): Draft | null => drafts.get(file.id) ?? drafts.get(file.shortcutDetails?.targetId ?? "") ?? null;

/** An item's description and the button to write it, for whoever may. */
function Described({ file, onDescribe }: { file: DriveFile; onDescribe: () => void }) {
  return (
    <>
      {file.description && (
        <>
          <h3 className="description-head">{t("details.description")}</h3>
          <DescriptionShown words={file.description} lines={file.leafenDescription} />
        </>
      )}
      {file.capabilities?.canEdit !== false && (
        <button className="outline-button" data-describes={file.id} data-tip={file.description ? t("details.changeDescriptionTip") : undefined} onClick={onDescribe}>
          {t(file.description ? "details.changeDescription" : "details.addDescription")}
        </button>
      )}
    </>
  );
}

/** `titled`: under a title of the preview's own, where the file is shown beside it already. */
export function DetailsBody({ file, titled, onHide, onSaid }: { file: DriveFile; titled: boolean; onHide: () => void; onSaid: (words: string) => void }) {
  const { refresh, fail, detailsPart } = useDrive();
  const shortcut = file.mimeType === SHORTCUT ? file : null;
  const target = useTarget(shortcut);
  const item = shortcut ? target : file, broken = brokenOf(file), app = item ? appPlaceOf(item) : undefined;
  const [describing, setDescribing] = useState<Draft | null>(() => ((kept) => kept && { ...kept, back: false })(draftOf(file)));
  const describe = (of: DriveFile, lines: DescriptionLine[] | null, was = JSON.stringify(lines)) => {
    if (lines) drafts.set(of.id, { file: of, lines, was });
    else drafts.delete(of.id);
    setDescribing(drafts.get(of.id) ?? null);
  };
  // Another item's details begin with its own description, being written still where it was left so; one only opened isn't kept.
  const now = useRef(file);
  now.current = file;
  const body = useRef<HTMLDivElement>(null);
  const [of, setOf] = useState(file.id);
  if (of !== file.id) {
    const left = describing && drafts.get(describing.file.id), back = draftOf(file);
    if (left && !written(left)) drafts.delete(left.file.id);
    setOf(file.id);
    setDescribing(back && { ...back, back: true });
  }
  // Shown as it is written, before the server has it; refused, the editor has it again, so what was written isn't lost.
  const save = async (of: DriveFile, lines: DescriptionLine[]) => {
    describe(of, null);
    if (JSON.stringify(lines) === JSON.stringify(linesOf(of))) return;
    const words = { description: wordsOf(lines), leafenDescription: lines };
    const { failed } = await eachShown([of], ({ id }) => ({ id, ...words }), ({ id }) => api.update(id, { leafenDescription: lines }), { answered: (answer) => answer, refused: refresh });
    if (!failed.length) return onSaid(t("details.descriptionSaved"));
    fail(failed[0].error);
    const again: Draft = { file: of, lines, was: "" };
    drafts.set(of.id, again);
    // It takes the keyboard from the pane it covers, not from where the person is by now.
    if (draftOf(now.current) === again) setDescribing({ ...again, back: !heldByNone() && !body.current?.contains(document.activeElement) });
  };
  const described = (of: DriveFile) => <Described file={of} onDescribe={() => describe(of, linesOf(of))} />;
  return (
    // While a description is written the rest steps aside for it.
    <div className={`details-body parted${describing ? " describing" : ""}`} ref={body}>
      <div className="details-about">
        {!titled && !describing && (
          <div className="details-art">
            {broken === "DELETED" ? <Icon name="trash" size={96} /> : <Thumbnail file={item ?? file} size={likeFolder(file) ? 107 : 96} />}
            {item?.mimeType.startsWith("video/") && !broken && <VideoOpened file={item} />}
          </div>
        )}
        {describing ? (
          <Fragment key={describing.file.id}>
            <KeyboardInPlace stands={() => body.current?.querySelector<HTMLElement>(`[data-describes="${describing.file.id}"]`)} />
            <DescriptionEditor
              start={describing.lines} back={describing.back}
              onKeep={(lines) => drafts.set(describing.file.id, { ...describing, lines })}
              onHide={onHide}
              onCancel={() => describe(describing.file, null)}
              onSave={(lines) => void save(describing.file, lines)}
            />
          </Fragment>
        ) : item && !broken && described(item)}
      </div>
      {app ? <p className="app-said">{appManages(app)}</p> : item ? <SharingParts file={item} /> : target === null && <ItemLimits file={file} />}
      {item && !broken && (
        <>
          {!app && <LabelSection of={file.id} file={item} />}
          <Part icon="info" title={item.mimeType === FOLDER ? t("details.folderDetails") : t("details.fileDetails")} start ask={detailsPart}>
            <ItemFacts file={item} />
            {item.leafenSearchedText && <p className="muted">{t(item.leafenSearchedText === "partial" ? "details.searchedPartial" : "details.searchedUnread")}</p>}
          </Part>
        </>
      )}
      {shortcut && target !== undefined && <ShortcutPart shortcut={shortcut} target={target}>{described(shortcut)}</ShortcutPart>}
    </div>
  );
}
