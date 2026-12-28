// Why the person may put no file in a folder, as the screens say it, or null where they may: the organization may let them make
// and upload none anywhere, though a folder is theirs to make and what is there to move; else the folder itself may take nothing
// from them. Whatever makes a file or takes one dropped asks this first — the New menu and its keys, the lists, Home, the tree,
// a copy —, so that none leads the person to a file the server then refuses.
import type { MessageKey } from "../i18n";
import type { OrganizationLets } from "../settingsWire.generated";

export const whyNoFiles = (organization: Pick<OrganizationLets, "createFiles">, shut = false): MessageKey | null =>
  !organization.createFiles ? "refused.making" : shut ? "refused.addsNothing" : null;
