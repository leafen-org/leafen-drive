// An item's facts in the details: its kind, its size, where it is, whose it
// is, and when it was changed, opened and made; a shortcut's are its own,
// ending with the item it points to.
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { formatNumericDay as dayOf, formatSize, kindName, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { folderPath, go } from "../router";
import { useOrganization } from "../share/GeneralAccess";
import { useDrive } from "../state";
import { appPlaceOf } from "./appPlaces";
import { outOfReach } from "./following";
import { useKeeping } from "./keeping";
import { useOfFile } from "./ofFile";
import { likeFolder } from "./shortcuts";
import { knownFolders } from "./shown";

/** Whether what a file takes is the organization's storage, said so to whoever doesn't own it: a shared drive's, or of someone in the organization. */
const organizations = (file: DriveFile) => Boolean(file.driveId) || !(file.owners?.[0]?.me || file.leafenOwnerOutside);

/** A folder's name, read; as the screens know it where the drive doesn't answer, unless it is out of the person's reach. */
const nameOf = (id: string) => api.get(id).then((folder) => folder.name, (error: unknown) => {
  const known = knownFolders.get(id)?.name;
  if (known === undefined || outOfReach(error)) throw error;
  return known;
});

/** The name of the folder an item is in: "" where the person doesn't see it, null while it is read, never that of the item shown before. */
function useLocation(file: DriveFile): string | null {
  const { about } = useDrive();
  const parent = file.parents?.[0];
  const top = parent === about.rootFolderId;
  const { now } = useOfFile(top ? undefined : parent, nameOf, "");
  if (!parent) return "";
  return top ? t("nav.myDrive") : now ?? knownFolders.get(parent)?.name ?? null;
}

/** `original`: the item a shortcut points to and what its chip does, where the person can open it. */
export function ItemFacts({ file, original }: { file: DriveFile; original?: { name: string; open: () => void } }) {
  const { about } = useDrive();
  const organization = useOrganization();
  const keeping = useKeeping();
  const location = useLocation(file);
  const app = appPlaceOf(file), shortcut = file.mimeType === SHORTCUT;
  const who = app ? undefined : file.driveId ? file.leafenCreator : file.owners?.[0];
  return (
    <dl className="facts">
      <dt>{t("details.type")}</dt>
      <dd>{shortcut ? t("details.shortcutTo", { kind: kindName(shownKind(file)) }) : kindName(shownKind(file))}</dd>
      {file.size !== undefined && !shortcut && (
        <>
          <dt>{t("details.size")}</dt>
          <dd>{formatSize(file.size)}</dd>
          <dt>{t("details.storageUsed")}</dt>
          <dd>{formatSize(file.quotaBytesUsed)}{!app && organizations(file) && ` ${t("details.ownedBy", { owner: organization })}`}</dd>
        </>
      )}
      {/* A picture's width by its height. */}
      {file.imageMediaMetadata?.width !== undefined && file.imageMediaMetadata.height !== undefined && (
        <>
          <dt>{t("details.size")}</dt>
          <dd>{t("details.dimensions", { width: String(file.imageMediaMetadata.width), height: String(file.imageMediaMetadata.height) })}</dd>
        </>
      )}
      {location !== "" && (
        <>
          <dt>{t("details.location")}</dt>
          <dd className="detail-where">
            {/* The folder it is in, a chip that goes there; its room is there while it is read. */}
            {location !== null && (
              <button className="detail-place" onClick={() => go(folderPath(file.parents?.[0] ?? about.rootFolderId, about.rootFolderId))}>
                <Icon name={file.parents?.[0] === about.rootFolderId ? "drive" : "folder"} size={18} />
                <span>{location}</span>
              </button>
            )}
          </dd>
        </>
      )}
      {/* A shared drive's file has no owner: it says who made it, where that is known. */}
      {who && (
        <>
          <dt>{t(file.driveId ? "drives.creator" : "details.owner")}</dt>
          <dd>{who.me ? t("owner.me") : who.displayName || who.emailAddress}</dd>
        </>
      )}
      <dt>{t("details.modified")}</dt>
      <dd className="detail-dated">
        {file.lastModifyingUser ? t(file.lastModifyingUser.me ? "details.modifiedByMe" : "details.modifiedBy", { when: dayOf(file.modifiedTime), who: file.lastModifyingUser.displayName ?? "" }) : dayOf(file.modifiedTime)}
        {/* A file's own versions from beside when it changed. */}
        {!app && file.mimeType !== FOLDER && file.capabilities?.canReadRevisions !== false && !file.mimeType.startsWith("application/vnd.google-apps") && (
          <button className="icon-button small" aria-label={t("menu.versions")} data-tip={t("menu.versions")} onClick={() => keeping.versions(file)}>
            <Icon name="restore" size={18} />
          </button>
        )}
      </dd>
      {file.viewedByMeTime && !shortcut && (
        <>
          <dt>{t("details.opened")}</dt>
          <dd>{t("details.openedByMe", { when: dayOf(file.viewedByMeTime) })}</dd>
        </>
      )}
      <dt>{t("details.created")}</dt>
      <dd>{dayOf(file.createdTime)}</dd>
      {original && (
        <>
          <dt>{t(likeFolder(file) ? "shortcut.originalFolder" : "shortcut.originalFile")}</dt>
          <dd>
            <button className="detail-place" onClick={original.open}>
              <KindIcon kind={shownKind(file)} size={18} />
              <span>{original.name}</span>
            </button>
          </dd>
        </>
      )}
    </dl>
  );
}
