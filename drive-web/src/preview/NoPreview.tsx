// What the preview says in place of a file it doesn't draw: one it has no
// view for, or one that failed — with the download and the editor where they are
// there —, one its owner has put in their trash, which the others it is shared
// with see nothing of, and one that went while the list still showed it.
import { isSomeoneElses } from "@leafen/shared-web/someoneElses";
import type { DriveFile } from "../api";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import type { DecidingApp } from "../refusals";
import "./noPreview.css";

/** Whether the file is in its owner's trash as someone else opens it; a shared drive's trash is its members' own. */
export const inOwnersTrash = (file: DriveFile | null): boolean => file?.trashed === true && isSomeoneElses(file);

/** Why the server no longer answers for a file: deleted forever, an app's that says who sees it, or not there for the person. */
export type Missing = "gone" | DecidingApp | true;

/** One that went says so, and offers nothing: neither its download nor its editor would find it. */
export function Went({ why }: { why: Missing }) {
  const [title, body] = why === "gone" ? [t("preview.goneTitle"), t("preview.goneBody")]
    : why === true ? [t("preview.unreachableTitle"), t("refused.notFound")] : [t("apps.files.decidesTitle"), t("apps.files.decides", { app: why.name })];
  return (
    <div className="pv-card" role="alert">
      <h2>{title}</h2>
      <p>{body}</p>
    </div>
  );
}

export function NoPreview({ file, message, onDownload, onOpen }: { file: DriveFile | null; message?: string; onDownload?: () => void; onOpen?: () => void }) {
  if (inOwnersTrash(file)) {
    return (
      <div className="pv-card owners-trash">
        <p>{t("preview.ownersTrashTitle")}</p>
        <p>{t("preview.ownersTrashBody")}</p>
      </div>
    );
  }
  return (
    <div className="pv-card">
      <h2>{t(message ? "preview.failedTitle" : "preview.noPreview")}</h2>
      {message && <p>{message}</p>}
      <div className="pv-card-actions">
        {onDownload && (
          <button className="pill-button primary" onClick={onDownload}>
            <Icon name="download" size={18} /> {t("preview.download")}
          </button>
        )}
        {onOpen && file && (
          <button className="pill-button" onClick={onOpen}>
            <KindIcon kind={shownKind(file)} size={18} /> {t("preview.open")}
          </button>
        )}
      </div>
    </div>
  );
}
