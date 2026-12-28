// The uploads panel over the page's foot: how many are going up, how long is
// left and a way to stop them all; a line for each, the last batch first and
// each batch in the order it was chosen — a folder one line, with how many of
// the items in it are there.
import { useEffect, useRef, useState } from "react";
import { kindOf, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { useDrive } from "../state";
import { cancelUploads, cancelledNow, clearUploads, keepApart, useUploads, type Upload } from "../files/uploads";
import { announce } from "./announcing";
import { StopUploads } from "./StopUploads";
import { UploadProblems } from "./UploadProblems";
import { DoneMark, PanelHead } from "./FootPanel";

export function Uploads() {
  const uploads = useUploads();
  const { openDialog } = useDrive();
  const [small, setSmall] = useState(false);
  const running = uploads.filter((item) => item.state === "running");
  const failed = uploads.filter((item) => item.state === "failed");
  const left = useTimeLeft(running);
  useSaidOpen(uploads.length > 0, small);
  if (!uploads.length) return null;
  const done = uploads.filter((item) => item.state === "done").length;
  const cancelled = cancelledNow();
  const title = running.length ? t("upload.title.running", { count: running.length }) : failed.length ? t("upload.title.failed", { count: failed.length })
    : cancelled ? t("upload.title.cancelled", { count: cancelled }) : t("upload.title.done", { count: done });
  const again = failed.filter((item) => item.again);
  // Why they failed is said over them when it is one thing, and by each in the window its mark opens.
  const why = new Set(failed.flatMap((item) => item.problems?.map((one) => one.why) ?? []));
  const saidOver = why.size === 1 && [...why][0];
  return (
    <section className="uploads" aria-label={title} role="dialog">
      <PanelHead title={title} small={small} onFold={() => setSmall(!small)} onClose={() => (running.length ? openDialog(<StopUploads />) : clearUploads())} />
      {!small && (running.length > 0 || again.length > 0) && (
        <div className="uploads-strip">
          <span className="grow">{running.length ? left : saidOver || t("upload.someFailed")}</span>
          {running.length > 0 ? (
            <button className="text-button" aria-label={t("upload.cancelAll")} onClick={cancelUploads}>
              {t("dialog.cancel")}
            </button>
          ) : (
            <button className="text-button" onClick={() => again.forEach((item) => item.again?.())}>
              {t("upload.retryAll")}
            </button>
          )}
        </div>
      )}
      {!small && (
        <div className="uploads-list">
          {uploads.map((item) => (
            <Line key={item.id} item={item} />
          ))}
        </div>
      )}
    </section>
  );
}

function Line({ item }: { item: Upload }) {
  const { about, refresh, fail, openDialog } = useDrive();
  const problems = item.state === "failed" && item.problems?.length ? item.problems : null;
  // Of a folder, how many of its items didn't go; of one whose top couldn't be made, and of a file, that it failed.
  const some = item.folder && item.folder.landed > 0 && problems ? t("upload.countFailed", { failed: problems.length, total: item.folder.total }) : "";
  const there = () => go(folderPath(item.folder ? (item.file?.id ?? about.rootFolderId) : (item.file?.parents?.[0] ?? about.rootFolderId), about.rootFolderId));
  const part = item.size ? item.sent / item.size : item.folder?.total ? item.folder.landed / item.folder.total : 0;
  return (
    <div className={`upload-row ${item.state}`} role="group" aria-label={item.name}>
      <KindIcon kind={item.folder ? "folder" : item.file ? shownKind(item.file) : kindOf(item.type ?? "")} size={16} />
      <span className="file-name">{item.name}</span>
      {some || item.state === "cancelled" ? <span className="upload-count">{some || t("upload.cancelled")}</span>
        : item.folder && item.state !== "failed" && <span className="upload-count">{t("upload.count", { landed: item.folder.landed, total: item.folder.total })}</span>}
      <span className="grow" />
      {item.state === "done" && item.version && (
        <button className="icon-button small upload-apart" aria-label={t("upload.keepApart")} title={t("upload.keepApart")} onClick={() => void keepApart(item).then(refresh, fail)}>
          <Icon name="copy" size={18} />
        </button>
      )}
      {item.version && <span className="upload-count">{t("upload.version", { number: item.version })}</span>}
      {item.state === "running" && (
        <button className="icon-button upload-ring" style={{ ["--sent" as string]: `${Math.round(part * 100)}%` }} aria-label={t("upload.cancel")} onClick={item.cancel}>
          <Icon name="close" size={14} />
        </button>
      )}
      {item.state === "done" && (
        // Done, it leads to where the file is: the line pointed at shows so.
        <button className="icon-button upload-done" aria-label={t(item.folder ? "upload.showFolder" : "upload.showLocation")} data-tip={t(item.folder ? "upload.showFolder" : "upload.showLocation")} onClick={there}>
          <DoneMark />
          <Icon name="folder" size={24} />
        </button>
      )}
      {item.state === "failed" && !some && <span className="error-text">{t("upload.failed")}</span>}
      {problems && (
        <button className="icon-button upload-trouble" aria-haspopup="dialog" aria-label={t("upload.problems")}
          data-tip={problems.length === 1 ? problems[0].why : some || t("upload.problems")}
          onClick={() => openDialog(<UploadProblems id={item.id} />)}>
          <Icon name="warning" size={20} filled />
        </button>
      )}
      {item.again && item.state === "failed" && (
        <button className="icon-button" aria-label={t("upload.retry")} title={t("upload.retry")} onClick={item.again}>
          <Icon name="reopen" size={18} />
        </button>
      )}
    </div>
  );
}

/** How long is left of what is going up, by how fast it has been since it began. */
function useTimeLeft(running: Upload[]): string {
  const began = useRef<{ at: number; sent: number } | null>(null);
  const [, tick] = useState(0);
  const sent = running.reduce((sum, item) => sum + item.sent, 0);
  const size = running.reduce((sum, item) => sum + item.size, 0);
  const any = running.length > 0;
  useEffect(() => {
    began.current = any ? { at: Date.now(), sent: 0 } : null;
    if (!any) return;
    const timer = window.setInterval(() => tick((count) => count + 1), 1000);
    return () => window.clearInterval(timer);
  }, [any]);
  const since = began.current;
  if (!since || sent <= since.sent) return t("upload.starting");
  const minutes = ((size - sent) * (Date.now() - since.at)) / (sent - since.sent) / 60000;
  if (minutes < 1) return t("upload.leftLess");
  if (minutes < 60) return t("upload.leftMinutes", { count: Math.ceil(minutes) });
  return t("upload.leftHours", { count: Math.ceil(minutes / 60) });
}

/** The panel says to a screen reader how it now stands: shown or opened up, folded, closed. */
function useSaidOpen(shown: boolean, small: boolean): void {
  const was = useRef({ shown, small });
  useEffect(() => {
    const before = was.current;
    was.current = { shown, small };
    if (shown && (!before.shown || before.small !== small)) announce(t(small ? "announce.minimized" : "announce.maximized"));
    else if (!shown && before.shown) announce(t("announce.closed"));
  }, [shown, small]);
}
