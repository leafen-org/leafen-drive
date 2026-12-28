// What an item is reported for, each reason with what it takes in, so whoever
// reports it needn't guess: the keyboard starts on the first, none picked yet.
import { t, type MessageKey } from "../i18n";
import type { ReportReason } from "./sharingApi";
import "./share.css";

const reasons: ReportReason[] = ["spam", "intimate", "offensive", "harmful", "illegal"];

export function ReportReasons({ reason, onReason }: { reason: ReportReason | null; onReason: (reason: ReportReason) => void }) {
  return (
    <div className="report-reasons" role="radiogroup" aria-label={t("block.reportTitle")}>
      {reasons.map((each, at) => (
        <label key={each} className="share-check">
          <input type="radio" name="reason" autoFocus={at === 0} checked={reason === each} aria-describedby={`report-${each}`} onChange={() => onReason(each)} />
          <span>
            {t(`block.reason.${each}` as MessageKey)}
            <span id={`report-${each}`} className="share-check-hint">{t(`block.about.${each}` as MessageKey)}</span>
          </span>
        </label>
      ))}
    </div>
  );
}
