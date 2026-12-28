// The console's log of what was done with files: who viewed, took, made,
// changed, shared or deleted which file, when and through what.
import { useState } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { NO_SIGN_IN } from "../driveTypes";
import { kindName, kindOf } from "../format";
import { t, type MessageKey } from "../i18n";
import { rolesOn } from "../share/roles";
import { adminApi, type AdminAct } from "./adminApi";
import { addressShown, LogAddresses } from "./LogAddresses";
import { LogPage, stamp, type LogHead, type LogLine } from "./LogPage";
import { through } from "./logWords";
import { organizationOf, type ScreenProps } from "./useAdmin";
import { labelled } from "../i18n/joined";
import { fromTo } from "@leafen/shared-web/fromTo";

const events = {
  view: "admin.driveLog.view", download: "admin.driveLog.download", access_item_content: "admin.driveLog.access", sync_item_content: "admin.driveLog.sync", search: "admin.driveLog.search",
  create: "admin.driveLog.create", upload: "admin.driveLog.upload", copy: "admin.driveLog.copy", source_copy: "admin.driveLog.sourceCopy", edit: "admin.driveLog.edit", rename: "admin.driveLog.rename",
  move: "admin.driveLog.move", trash: "admin.driveLog.trash", untrash: "admin.driveLog.untrash", delete: "admin.driveLog.delete", change_owner: "admin.driveLog.ownerChange", change_user_access: "admin.driveLog.userAccess",
  change_document_visibility: "admin.driveLog.visibilityChange", publish_change: "admin.driveLog.publishChange", label_added: "admin.driveLog.labelAdded", label_removed: "admin.driveLog.labelRemoved", label_field_value_changed: "admin.driveLog.labelChanged",
  disable_inherited_permissions: "admin.driveLog.limit", enable_inherited_permissions: "admin.driveLog.unlimit", change_acl_editors: "admin.driveLog.editorsShare",
  shared_drive_settings_change: "admin.log.driveSettings", add_lock: "admin.driveLog.lock", remove_lock: "admin.driveLog.unlock", takeout: "admin.driveLog.takeout",
} satisfies Record<string, MessageKey>;

const eventName = (name: string) => (name in events ? t(events[name as keyof typeof events]) : t(name.startsWith("comment_") ? "admin.driveLog.comment" : name.startsWith("approval_") ? "admin.driveLog.approval" : "admin.driveLog.other"));

const visibilities = {
  private: "admin.driveLog.private", shared_internally: "admin.driveLog.shared", people_within_domain_with_link: "admin.driveLog.organizationLink", public_in_the_domain: "admin.driveLog.organization",
  people_with_link: "admin.driveLog.link", public_on_the_web: "admin.driveLog.public",
} satisfies Record<string, MessageKey>;

const visibilityName = (word: string) => (word in visibilities ? t(visibilities[word as keyof typeof visibilities]) : word);

/** A shared drive's setting, in the words of the window that changes it; the organization is `organization`. */
function driveSetting(name: string, organization: string): string {
  if (name === "cross_domain_sharing") return t("drives.outside", { organization });
  if (name === "direct_acl") return t("drives.nonMembers");
  if (name === "file_organizer_can_share_folders") return t("drives.managersShareFolders");
  return `${t("drives.copyWho")} · ${t(name === "writers_can_download" ? "drives.copyContributors" : "drives.copyViewers")}`;
}

/** A folder's name, the top one's in the screen's language: every My Drive is kept by the one name. */
const folder = (name: string) => (name === "My Drive" ? t("nav.myDrive") : name);

/** What an event did, in a line, beside the file it names. */
function told(act: AdminAct, of: (name: string) => string, organization: string): string {
  const before = of("old_value");
  const after = of("new_value");
  // A role goes by the name the window that gives it calls it there.
  const role = (word: string) => (word ? rolesOn([{ driveId: of("shared_drive_id"), mimeType: of("mime_type") }]).named(word) : t("admin.driveLog.noAccess"));
  switch (act.name) {
    case "change_user_access":
    case "change_document_visibility": {
      const target = of("target_user") === "anyone" ? t("admin.driveLog.public") : of("target_user") || t("admin.driveLog.organization");
      return labelled(target, fromTo(role(before), role(after)));
    }
    case "change_acl_editors":
      return labelled(t("share.editorsCanShare"), t(after === "writers" ? "admin.on" : "admin.off"));
    case "shared_drive_settings_change":
      return labelled(driveSetting(of("shared_drive_settings_change_type"), organization), t(of("new_settings_state") === "restricted" ? "admin.off" : "admin.on"));
    case "change_owner":
      return fromTo(of("owner"), of("new_owner"));
    case "publish_change": {
      const said = (word: string) => (word === "unpublished" ? t("admin.driveLog.unpublished") : visibilityName(word));
      return fromTo(said(before), said(after));
    }
    case "label_added":
    case "label_removed":
    case "label_field_value_changed":
      return [of("label_title"), of("rule_name") && t("admin.driveLog.byRule", { rule: of("rule_name") })].filter(Boolean).join(" · ");
    case "rename":
      return fromTo(fileNameInLine(before), fileNameInLine(after));
    case "move":
      return fromTo(folder(before), folder(after));
    case "copy":
      return t("admin.driveLog.copiedFrom", { name: fileNameInLine(before) });
    case "source_copy":
      return t("admin.driveLog.copiedTo", { name: fileNameInLine(after) });
    case "search":
      return of("search_query");
    case "takeout":
      return t("admin.driveLog.takeoutFiles", { count: Number(of("files")) });
  }
  return eventName(act.name);
}

/** The log's columns, in their order: all of them in an event's details and in a file taken out, those not `off` in the table till they are chosen. */
const heads: LogHead[] = [
  { label: "admin.log.date", fixed: true }, { label: "admin.driveLog.id" }, { label: "admin.driveLog.name" }, { label: "admin.driveLog.type" }, { label: "admin.driveLog.before" }, { label: "admin.driveLog.visibility" },
  { label: "admin.log.event" }, { label: "admin.log.description", kind: "opens", fixed: true }, { label: "admin.log.actor", kind: "actor" }, { label: "admin.driveLog.owner" }, { label: "admin.driveLog.newOwner", off: true },
  { label: "admin.driveLog.target", off: true }, { label: "admin.driveLog.sharedDrive", off: true }, { label: "admin.log.through" }, { label: "admin.log.address" },
];

/** The filters that are an event's own parameters, by their names in the log. */
const parameters = { doc: "doc_id", owner: "owner", newOwner: "new_owner", target: "target_user", before: "old_visibility", visibility: "visibility", drive: "shared_drive_id" };

export function DriveLog({ data, reload, notify, open }: ScreenProps) {
  const [hidden, setHidden] = useState(false);
  return (
    <LogPage path="reporting/audit/drive" file="drive-log" wide notify={notify} open={open} over={<LogAddresses data={data} reload={reload} notify={notify} hidden={hidden} />}
      filters={[
        { id: "date", label: "admin.log.date", field: "time", kind: "dates" },
        { id: "event", label: "admin.log.event", field: "event_name", kind: "choice", options: Object.entries(events).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "actor", label: "admin.log.actor", field: "actor", kind: "person" },
        { id: "title", label: "admin.driveLog.name", field: "doc_title", kind: "text", words: true },
        { id: "owner", label: "admin.driveLog.owner", field: "owner", kind: "text" },
        { id: "newOwner", label: "admin.driveLog.newOwner", field: "new_owner", kind: "text" },
        { id: "target", label: "admin.driveLog.target", field: "target_user", kind: "text" },
        { id: "before", label: "admin.driveLog.before", field: "old_visibility", kind: "choice", options: Object.entries(visibilities).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "visibility", label: "admin.driveLog.visibility", field: "visibility", kind: "choice", options: Object.entries(visibilities).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "doc", label: "admin.driveLog.id", field: "doc_id", kind: "text" },
        { id: "drive", label: "admin.driveLog.sharedDrive", field: "shared_drive_id", kind: "text" },
        { id: "caller", label: "admin.log.through", field: "caller", kind: "choice", options: ["USER", "KEY", "DEVICE"].map((value) => ({ value, label: through(value) })) },
        { id: "address", label: "admin.log.address", field: "ip_address", kind: "text" },
      ]}
      columns="leafen:drive:admin:drive-log-columns" heads={heads}
      read={async (on, asked) => {
        const filters = Object.entries(parameters).flatMap(([id, name]) => (on[id] ? [`${name}==${on[id].value}`] : [])).join(",");
        const answer = await adminApi.log("drive", { ...asked, eventName: on.event?.value ?? "", query: on.title?.value ?? "", caller: on.caller?.value ?? "", actorIpAddress: on.address?.value ?? "", filters });
        setHidden(Boolean(answer.addressesHidden));
        return {
          next: answer.nextPageToken,
          lines: answer.items.flatMap((activity) => activity.events.map((act, at): LogLine => {
            const of = (name: string) => act.parameters.find((each) => each.name === name)?.value ?? "";
            const line = [stamp(activity.id.time), of("doc_id"), of("doc_title"), of("mime_type") && kindName(kindOf(of("mime_type"))), visibilityName(of("old_visibility")), visibilityName(of("visibility")),
              eventName(act.name), told(act, of, organizationOf(data)), activity.actor.email || activity.actor.displayName || t(activity.actor.profileId === NO_SIGN_IN ? "admin.driveLog.noSignIn" : "admin.driveLog.server"),
              of("owner"), of("new_owner"), of("target_user") === "anyone" ? t("admin.driveLog.public") : of("target_user"), of("shared_drive_id"), of("app_name") || through(activity.actor.callerType), addressShown(activity)];
            return { id: `${activity.id.uniqueQualifier}-${at}`, cells: line, facts: heads.map(({ label }, index): [string, string] => [t(label), line[index]]) };
          })),
        };
      }} />
  );
}
