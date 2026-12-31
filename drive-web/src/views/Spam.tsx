// What the person reported, their spam: it shows here alone, goes for good
// after thirty days, and comes back to where it was when it is no spam after
// all.
import { useEffect, useRef, useState } from "react";
import { api, type DriveFile } from "../api";
import { eachItem, told } from "../files/each";
import { eachShown } from "../files/doing";
import { useActions } from "../files/actions";
import { dateGroup } from "../files/dateGroups";
import { spamMenu } from "../files/fileMenu";
import { FileTable } from "../files/FileTable";
import { columnsFor, keepSort, orderFor, queryFor, sortOf, timeColumns, type Sort, type Source } from "../files/listing";
import { SortButton, sortedBy, SortRow } from "../files/Sorting";
import { usePickingFingers } from "../files/pickingFingers";
import { usePicking } from "../files/picking";
import { useSelectBand } from "../files/selectBand";
import { ListEnd, usePages } from "../files/pages";
import { fileEdits, keptFiles } from "../files/shown";
import { t } from "../i18n";
import { PickedCount } from "../files/SelectionBar";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { Confirm } from "../share/parts";
import { sharingApi } from "../share/sharingApi";
import { DetailsButton } from "../shell/DetailsButton";
import { ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import "../share/share.css";

const SPAM: Source = { kind: "spam" };

export function Spam() {
  const { tick, fail, notify, refresh, refreshAside, layout, settings, setFocused, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  const actions = useActions();
  const [sort, setSort] = useState(() => sortOf(SPAM, settings.foldersFirst));
  const reorder = (next: Sort) => (setSort(next), keepSort(SPAM, next));
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [deleting, setDeleting] = useState<DriveFile[] | "all" | null>(null);
  const { items: files, more, all } = usePages(
    (token) => api.list(queryFor(SPAM, { words: "" }), orderFor(SPAM, sort), token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    `spam ${orderFor(SPAM, sort)}`, tick, fail, { keep: keptFiles, edits: fileEdits },
  );
  // It picks as every list picks (⇧ up to an item too).
  const picking = usePicking(files);
  const { selected, setSelected, letGo, picked, select } = picking;
  const area = useRef<HTMLDivElement>(null);
  // Nothing opens here: a tap picks too.
  usePickingFingers(area, files, picking, null);
  const band = useSelectBand(selected, setSelected, letGo);
  useEffect(() => setSelected(new Set()), [tick, setSelected]);
  const { columns, main } = columnsFor(SPAM, sort, { words: "" });
  const each = async (chosen: DriveFile[], act: (id: string) => Promise<unknown>, said: string) => {
    const { done, failed } = await eachItem(chosen, (file) => act(file.id));
    refresh();
    if (!done.length) return fail(failed[0].error);
    notify(told(said, failed));
  };
  // Out of the spam at once, back in the lists it belongs in as the server gives it; undone, it is in the spam as it was.
  const free = async (chosen: DriveFile[]) => {
    const { done, failed } = await eachShown(chosen, () => null, (file) => sharingApi.notSpam(file.id), { answered: (file) => file, refused: refresh });
    refreshAside();
    if (!done.length) return fail(failed[0].error);
    const back = () => void eachItem(done.map(({ item }) => item), (file) => sharingApi.spamAgain(file.id)).then((again) => (refresh(), again.failed.length && fail(again.failed[0].error)));
    notify(told(t("spam.freed"), failed), [{ label: t("toast.undo"), run: back, redo: () => void free(done.map(({ item }) => item)) }]);
  };
  const remove = (what: DriveFile[] | "all") => {
    setDeleting(null);
    if (what === "all") void sharingApi.deleteSpam().then(() => (refresh(), notify(t("spam.emptied"))), fail);
    else void each(what, sharingApi.deleteSpam, t("keep.deleted"));
  };
  const showDetails = (file: DriveFile, tab: "details" | "activity" = "details") => (setFocused(file), setDetailsTab(tab), setDetailsPart(null), setDetailsOpen(true));
  const items = (chosen: DriveFile[]) => spamMenu(chosen, actions, showDetails, { free: () => void free(chosen), remove: () => setDeleting(chosen) });
  return (
    <div className="file-view spam" ref={area} {...band.hears}>
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("nav.spam")}</h1>
          {/* Its details beside, and no layout to choose. */}
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
        {(picked.length > 0 || band.holding) && (
          <div className="selection-bar" role="toolbar">
            <PickedCount count={picked.length} onClear={() => setSelected(new Set())} onAll={picking.everyFor(all)} />
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("spam.notSpam")} title={t("spam.notSpam")} onClick={() => void free(picked)}>
              <Icon name="restore" size={18} />
            </button>
            <i className="selection-rule" />
            <button className="icon-button small" aria-label={t("keep.deleteButton")} title={t("keep.deleteButton")} onClick={() => setDeleting(picked)}>
              <Icon name="trash" size={18} />
            </button>
          </div>
        )}
      </ViewTop>
      <ViewList>
        {files === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : files.length === 0 ? (
          <div className="empty">
            <div className="empty-art" aria-hidden />
            <h2>{t("spam.emptyTitle")}</h2>
            <p>{t("spam.emptyBody")}</p>
          </div>
        ) : (
          <>
            <div className="banner trash-banner">
              <span className="grow">{t("spam.banner")}</span>
              <button className="text-button" onClick={() => setDeleting("all")}>
                {t("spam.empty")}
              </button>
            </div>
            {layout === "grid" && <SortRow source={SPAM} sort={sort} onSort={reorder} />}
            <FileTable
              files={files} columns={columns} main={main} layout={layout} selected={selected} onSelect={select} onOpen={() => undefined}
              onMenu={(file, x, y) => setMenu({ items: items(selected.has(file.id) ? picked : [file]), x, y })} onAction={() => undefined} quiet
              // Cut into dates while it goes by when each was shared.
              group={sort.key === "sharedWithMeTime" ? (file) => dateGroup(file.sharedWithMeTime) : undefined}
              sorted={{
                column: sort.key === "name" ? "name" : (timeColumns[sort.key] ?? null), descending: sort.descending, by: ["name", columns[1]],
                onSort: (column) => reorder(sortedBy(sort, column === "name" ? "name" : sort.key === "name" ? "sharedWithMeTime" : sort.key)),
              }}
              headEnd={<SortButton source={SPAM} sort={sort} onSort={reorder} />}
            />
            <ListEnd more={more} />
          </>
        )}
        {band.box}
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
      {deleting && (
        <Confirm title={t("keep.deleteTitle")} yes={t("keep.deleteButton")} onNo={() => setDeleting(null)} onYes={() => remove(deleting)}>
          <p>{t("spam.deleteBody")}</p>
        </Confirm>
      )}
    </div>
  );
}
