// The band over a file previewed that tells of its approvals: one under way —
// waiting for the person, with their answer on it, or for the others asked —,
// the version approved last, or one approved before; the way to the approvals
// beside the file, and a way to put the band away until the file is opened
// again. Once the approvals have been beside the file, the band says only that
// they are its approvals, till another is asked for: told of at once by their
// list there, and by the band, with its answers, while an earlier one is read.
import { approvalStanding } from "@leafen/shared-web/approvalStanding";
import { useEffect, useState, type ReactNode } from "react";
import { api, FOLDER, readAll, type Approval, type DriveFile, type DriveUser } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { useOfFile } from "./ofFile";
import "./approvals.css";

/** Every approval of a file, newest first. */
export const approvalsOf = (id: string): Promise<Approval[]> =>
  readAll((token) => api.approvals(id, token).then((answer) => ({ items: answer.items, next: answer.nextPageToken })));

/** The answer a band's button asks first, as the approvals open beside the file, null for none; each press a new one. */
export type Asked = { kind: "approve" | "decline" | null };

export function useApprovalBand({ file, given, open, onOpen }: {
  file: DriveFile | null; /** The approval the preview was opened at, "" for none. */ given: string;
  /** Whether the approvals are beside the file. */ open: boolean; onOpen: () => void;
}): { band: ReactNode; at: string; ask: Asked | null; /** Hears which of them is open beside the file, null for their list. */ onOpened: (approval: string | null) => void } {
  const { about } = useDrive();
  const [at, setAt] = useState(given);
  const [ask, setAsk] = useState<Asked | null>(null);
  // The newest of them as they were beside the file last, null where they weren't yet.
  const [seen, setSeen] = useState<string | null>(null);
  const [beside, onOpened] = useState<string | null>(null);
  const [away, setAway] = useState(false);
  const id = file && !file.trashed && file.mimeType !== FOLDER ? file.id : "";
  useEffect(() => {
    setAt(given);
    setAsk(null);
    setSeen(null);
    onOpened(null);
    setAway(false);
  }, [id, given]);
  const { now: approvals } = useOfFile<Approval[]>(id || undefined, approvalsOf, []);
  const newest = approvals?.[0]?.approvalId;
  // Beside the file, the newest is seen in their list or opened itself; not over an earlier one being read as it was asked for.
  const told = open && (seen === null || beside === null || beside === newest);
  useEffect(() => void (told && newest && setSeen(newest)), [told, newest]);
  // An answer asked for from here was asked as they opened: opened again another way, they ask nothing.
  useEffect(() => void (open || setAsk(null)), [open]);
  const rest = { at, ask, onOpened };
  if (!file || !id || away || !approvals?.length) return { band: null, ...rest };
  const show = (approval: string, kind?: Asked["kind"]) => (setAt(approval), setAsk({ kind: kind ?? null }), onOpen());
  const isMe = (person: DriveUser) => person.me || person.permissionId === about.user.permissionId;
  const stands = approvalStanding(approvals, file, isMe);
  const onAway = open ? undefined : () => setAway(true);
  const details = (approval: string) => <button onClick={() => show(approval)}>{t("sign.details")}</button>;
  if (told || (open && !stands) || (seen === null ? given !== "" : seen === newest)) {
    // Newest first, as the drive lists them.
    const under = approvals.find((one) => one.status === "IN_PROGRESS");
    const back = (approvals.find((one) => one.approvalId === at) ?? under ?? approvals[0]).approvalId;
    return { ...rest, band: <Band title={t("details.tabApprovals")} acts={!open && details(back)} onAway={onAway} /> };
  }
  if (!stands) return { band: null, ...rest };
  const { approval, kind, waits } = stands;
  if (kind === "mine" || kind === "others") {
    const acts = kind === "mine" ? (
      <>
        <button onClick={() => show(approval, "approve")}>{t("approval.approve")}</button>
        <button onClick={() => show(approval, "decline")}>{t("approval.decline")}</button>
        {details(approval)}
      </>
    ) : details(approval);
    const said = kind === "mine" ? t("approval.band.mine") : t("approval.band.others", { count: waits });
    return { ...rest, band: <Band title={t("approval.status.IN_PROGRESS")} said={said} acts={acts} onAway={onAway} /> };
  }
  const kept = kind === "approved";
  return {
    ...rest,
    band: <Band title={t(kept ? "approval.band.approved" : "approval.band.earlier")} said={t(kept ? "approval.band.approvedBody" : "approval.band.earlierBody")} acts={details(approval)} onAway={onAway} />,
  };
}

function Band({ title, said, acts, onAway }: { title: string; said?: string; acts?: ReactNode; onAway?: () => void }) {
  return (
    <div className="sign-band approval-band" role="status" aria-label={said ? `${title} ${said}` : title}>
      <Icon name="initials" size={24} />
      <span className="approval-band-title">{title}</span>
      {said && <span className="approval-band-said">{said}</span>}
      {(acts || onAway) && (
        <span className="approval-band-end">
          {acts && <span className="approval-band-acts">{acts}</span>}
          {onAway && (
            <button className="approval-band-close" aria-label={t("approval.band.close")} data-tip={t("approval.band.close")} onClick={onAway}>
              <Icon name="close" size={20} />
            </button>
          )}
        </span>
      )}
    </div>
  );
}
