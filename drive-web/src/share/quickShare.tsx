// What stands beside a file's Share button: while someone waits for an answer
// to their request a dot is on the button, and under the arrow beside it are
// the quick things — answer the request, copy the link, mail the file — and who
// can open it now.
import { useEffect, useState } from "react";
import { api, type AccessProposal, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { useDrive } from "../state";
import { openedTo, useOrganization } from "./GeneralAccess";
import { LetterPage } from "./Letter";
import { LetterFor } from "./LetterFor";
import { isAlone, sharingApi } from "./sharingApi";

type Beside = Awaited<ReturnType<typeof sharingApi.beside>>;

/**
 * Opens a letter that mails a file to the people it is shared with — those of `only`'s addresses, where given; of a file no one else has yet, to
 * whoever is picked in it — or, for someone who may not share it, the link to send.
 */
export function useEmailFile(): (file: DriveFile, only?: string[]) => void {
  const { openDialog } = useDrive();
  const actions = useActions();
  return (file, only) =>
    file.capabilities?.canShare !== false
      ? openDialog(<LetterFor item={file} only={only} title={t(file.shared ? "share.letterTitle" : "share.emailFile")} />)
      : actions.share(file);
}

/**
 * Opens a letter to a file's owner alone, that their storage is full and what others change of the file isn't saved: whoever
 * edits it can write it, also one who may not share the file and sees no one else it is shared with. Its owner is as the file says.
 */
export function useTellOwnerFull(): (file: DriveFile) => void {
  const { openDialog } = useDrive();
  return (file) => {
    const people = (file.owners ?? []).map(({ permissionId, displayName, emailAddress }) => ({ id: permissionId, type: "user" as const, role: "owner" as const, displayName, emailAddress }));
    openDialog(<LetterPage item={file} people={people} title={t("storage.tellOwner")} says={t("storage.tellOwnerSays")} />);
  };
}

/** A file's quick sharing: its menu, how many wait for access, whether people outside can open it, and whether nobody but the person can. */
export function useQuickShare(file: DriveFile | null): { items: MenuItem[]; waiting: number; outside: boolean; alone: boolean } {
  const { tick, settings } = useDrive();
  const email = useEmailFile();
  const actions = useActions();
  const organization = useOrganization();
  const [requests, setRequests] = useState<AccessProposal[]>([]);
  const [beside, setBeside] = useState<Beside>({});
  const id = file?.id;
  const mayShare = file?.capabilities?.canShare !== false;
  useEffect(() => {
    setRequests([]);
    setBeside({});
    if (!id) return;
    let live = true;
    if (mayShare) api.proposals(id).then((answer) => live && setRequests(answer.accessProposals), () => undefined);
    sharingApi.beside(id).then((answer) => live && setBeside(answer), () => undefined);
    return () => {
      live = false;
    };
  }, [id, mayShare, tick]);
  if (!file) return { items: [], waiting: 0, outside: false, alone: true };
  const general = beside.leafenGeneral;
  const alone = isAlone(file, general);
  const members = general?.openTo ? general.openTo === "members" : Boolean(file.driveId);
  const who = general?.type === "anyone" ? t("share.anyone") : general?.type === "domain" ? openedTo(general, organization)
    : t(alone ? "share.onlyYou" : members ? "share.driveMembersCanOpen" : "share.someCanOpen");
  const count = requests.length;
  const badge = { text: String(count), said: t("share.requestsCount", { count }) };
  const answer: MenuItem[] = count ? [{ label: t("share.requests"), badge, icon: "share", onSelect: () => actions.share(file, requests[0].proposalId) }] : [];
  return {
    items: [
      ...answer,
      { label: t("share.copyLink"), icon: "link", onSelect: () => void actions.copyLink([file]) },
      { label: t("share.emailFile"), icon: "mail", onSelect: () => email(file) },
      "separator",
      { label: who, heading: true },
    ],
    waiting: requests.length,
    alone,
    // Whether such a file is marked is the organization's to say.
    outside: beside.leafenOutside === true && settings.organization.highlightExternalFiles !== false,
  };
}
