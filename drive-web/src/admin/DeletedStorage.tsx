// What was deleted for good and takes the server's disk yet, in the console's
// storage, the files and the deleted shared drives: how much, and the way to erase
// it now rather than after its 25 days.
import { useEffect, useState } from "react";
import { ConfirmDialog } from "../dialogs/ConfirmDialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import type { StorageDeleted, StorageErased } from "../storageWire.generated";
import { adminApi } from "./adminApi";
import { failed, shownBytes, type Notify } from "./useAdmin";

export function DeletedCard({ notify }: { notify: Notify }) {
  const { openDialog } = useDrive();
  const [deleted, setDeleted] = useState<StorageDeleted | null>(null);
  const [turn, setTurn] = useState(0);
  // Where holds are asked about each file, thousands of them take seconds to count.
  const [counting, setCounting] = useState(false);
  useEffect(() => {
    let live = true;
    adminApi.deletedStorage().then((read) => live && setDeleted(read), () => undefined);
    return () => {
      live = false;
    };
  }, [turn]);
  if (!deleted || deleted.fileCount + deleted.driveCount === 0) return null;
  const ask = (now: StorageDeleted) => {
    const files = now.fileCount - now.keptFileCount, drives = now.driveCount - now.keptDriveCount;
    const ofFiles = { count: files, used: shownBytes(now.usageBytes - now.keptBytes) }, ofDrives = { count: drives, used: shownBytes(now.driveBytes - now.keptDriveBytes) };
    openDialog(
      <ConfirmDialog title={t("admin.erase.ask")} action={t("admin.erase.button")} danger onConfirm={() => adminApi.eraseDeleted(now.upTo).then((erased) => {
        notify(saidErased(erased));
        setTurn((before) => before + 1);
      })}>
        {files > 0 ? t("admin.erase.askBody", ofFiles) : t("admin.erase.askDrives", ofDrives)}
        {files > 0 && drives > 0 && ` ${t("admin.erase.askDrivesToo", ofDrives)}`}
      </ConfirmDialog>,
    );
  };
  // Counted again as they press, so the question says what is there now and no more than it says goes.
  const press = () => {
    setCounting(true);
    adminApi.deletedStorage().then((now) => {
      setDeleted(now);
      if (someGoes(now)) ask(now);
    }, failed(notify)).finally(() => setCounting(false));
  };
  const { fileCount, usageBytes, driveCount, driveBytes } = deleted, keptBytes = deleted.keptBytes + deleted.keptDriveBytes;
  const drives = t("admin.erase.drives", { count: driveCount });
  return (
    <section className="ac-box ac-card">
      <h3><Icon name="trash" size={20} />{fileCount > 0 ? t("admin.erase.title") : drives}</h3>
      <div className="ac-used"><p><strong>{shownBytes(fileCount > 0 ? usageBytes : driveBytes)}</strong></p></div>
      {fileCount > 0 && driveCount > 0 && <p className="ac-taker"><Icon name="workspaces" size={20} /><span className="grow">{drives}</span><span>{shownBytes(driveBytes)}</span></p>}
      <p>{t("admin.erase.body")}</p>
      {keptBytes > 0 && <p className="muted">{t("admin.erase.kept", { used: shownBytes(keptBytes) })}</p>}
      {someGoes(deleted) && <button type="button" className="ac-link" disabled={counting} aria-busy={counting} onClick={press}>{t("admin.erase.now")}</button>}
    </section>
  );
}

/** Whether anything that was counted goes, not all of it being on hold. */
const someGoes = (now: StorageDeleted) => now.fileCount > now.keptFileCount || now.driveCount > now.keptDriveCount;

/** What an erasing came to: what went, and what a hold keeps. */
function saidErased({ fileCount, keptFileCount, driveCount, keptDriveCount }: StorageErased) {
  const said = [
    driveCount > 0 ? t("admin.erase.doneAll") : fileCount > 0 && t("admin.erase.done", { count: fileCount }),
    keptFileCount > 0 && t("admin.erase.stay", { count: keptFileCount }),
    keptDriveCount > 0 && t("admin.erase.stayDrives", { count: keptDriveCount }),
  ].filter(Boolean);
  return said.join(" ") || t("admin.erase.nothing");
}
