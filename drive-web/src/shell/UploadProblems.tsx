// What of an upload didn't go: each file and folder by its name with why, and
// all of them sent again.
import { Dialog } from "../dialogs/Dialog";
import { useUploads } from "../files/uploads";
import { t } from "../i18n";
import { useDrive } from "../state";

/** The most lines drawn; the rest are counted. */
const MOST = 500;

export function UploadProblems({ id }: { id: number }) {
  const { closeDialog } = useDrive();
  const item = useUploads().find((one) => one.id === id);
  const problems = item?.problems ?? [];
  return (
    <Dialog title={t("upload.problems")} wide="problems" onItself
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
          <button className="pill-button primary" disabled={!item?.again} onClick={() => (closeDialog(), item?.again?.())}>{t("upload.retryAll")}</button>
        </>
      }>
      <ul className="upload-problems" tabIndex={0} aria-label={t("upload.problems")}>
        {problems.slice(0, MOST).map((one, at) => (
          <li key={at}><span>{one.name}</span><span className="muted">{one.why}</span></li>
        ))}
        {problems.length > MOST && <li className="muted">{t("activity.more", { count: problems.length - MOST })}</li>}
      </ul>
    </Dialog>
  );
}
