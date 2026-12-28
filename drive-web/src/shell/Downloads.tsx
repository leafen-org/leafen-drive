// The download status at the page's foot: a folder, or several items, zipping
// before the browser takes them, stopped from its line; once ready it says how
// many files it zipped, marked done, and goes by itself, folded or not. One
// that failed says so and why, until the panel is closed or the line taken
// away. ⌥G then A brings the keyboard here.
import { useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { clearDownloads, removeDownload, useDownloads, type Download } from "../files/downloads";
import { announce } from "./announcing";
import { DoneMark, PanelHead } from "./FootPanel";
import { sendList } from "./keys";

export function Downloads() {
  const downloads = useDownloads();
  const [small, setSmall] = useState(false);
  const shown = useRef(false);
  const box = useRef<HTMLElement>(null);
  const going = downloads.length > 0 && downloads.every((one) => one.going);
  // Gone by itself, it leaves the keyboard that was on it to the list.
  useEffect(() => {
    const on = document.activeElement;
    if (!going || !(on instanceof HTMLElement) || !box.current?.contains(on)) return;
    on.blur();
    sendList("back");
  }, [going]);
  useEffect(() => {
    if (shown.current && !downloads.length) announce(t("announce.closed"));
    shown.current = downloads.length > 0;
    // The next one opens with its lines, however this one was left.
    if (!downloads.length) setSmall(false);
  }, [downloads.length]);
  if (!downloads.length) return null;
  const zipping = downloads.some((one) => one.state === "zipping");
  const failed = downloads.every((one) => one.state === "failed");
  const title = t(zipping ? "download.title.preparing" : failed ? "download.title.failed" : "download.title.ready");
  return (
    <section ref={box} className={going ? "uploads downloads going-off" : "uploads downloads"} aria-label={title} role="dialog">
      <PanelHead title={title} small={small} onFold={() => setSmall(!small)} onClose={clearDownloads} />
      {!small && (
        <div className="uploads-list">
          {downloads.map((one) => (
            <Line key={one.id} one={one} />
          ))}
        </div>
      )}
    </section>
  );
}

function Line({ one }: { one: Download }) {
  const said = one.state === "failed" ? t("download.failed") : one.state === "ready" ? t("download.zipped", { count: one.files ?? one.items }) : t("download.zipping");
  useEffect(() => announce(said), [said]);
  return (
    <div className={`upload-row download-row ${one.state === "zipping" ? "running" : one.state}${one.going ? " going-off" : ""}`} role="group" aria-label={said}>
      <KindIcon kind="archive" size={16} />
      <span className="upload-said">
        <span className="file-name">{said}</span>
        {one.state === "failed" && one.error && <span className="upload-why">{one.error}</span>}
      </span>
      <span className="grow" />
      {one.state === "zipping" ? (
        <button className="icon-button upload-ring download-ring" aria-label={t("download.cancel")} title={t("download.cancel")} onClick={one.cancel}>
          <Icon name="close" size={14} />
        </button>
      ) : one.state === "ready" ? (
        <span className="download-done" aria-hidden>
          <DoneMark />
        </span>
      ) : (
        <button className="icon-button" aria-label={t("download.remove")} title={t("download.remove")} onClick={() => removeDownload(one.id)}>
          <Icon name="close" size={18} />
        </button>
      )}
    </div>
  );
}
