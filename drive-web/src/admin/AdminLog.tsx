// The console's administrators' log: what was changed in the console, when, by
// whom and through what.
import { useState } from "react";
import { t } from "../i18n";
import { adminApi, type AdminAct, type AdminActivity } from "./adminApi";
import { useDefaultLabelsSaid } from "./labels/DefaultLabels";
import { addressShown, LogAddresses } from "./LogAddresses";
import { LogPage, stamp } from "./LogPage";
import { eventName, events, through, told } from "./logWords";
import type { ScreenProps } from "./useAdmin";

export function AdminLog({ data, reload, notify, open }: ScreenProps) {
  const [hidden, setHidden] = useState(false);
  useDefaultLabelsSaid(notify);
  const facts = (activity: AdminActivity, act: AdminAct): [string, string][] => [
    [t("admin.log.date"), stamp(activity.id.time)], [t("admin.log.event"), eventName(act)], [t("admin.log.description"), told(data, act)],
    [t("admin.log.actor"), activity.actor.email || activity.actor.displayName], [t("admin.log.through"), through(activity.actor.callerType)], [t("admin.log.address"), addressShown(activity)],
  ];
  return (
    <LogPage path="reporting/audit/admin" file="admin-log" notify={notify} open={open} over={<LogAddresses data={data} reload={reload} notify={notify} hidden={hidden} />}
      filters={[
        { id: "date", label: "admin.log.date", field: "time", kind: "dates" },
        { id: "event", label: "admin.log.event", field: "event_name", kind: "choice", options: Object.entries(events).map(([value, label]) => ({ value, label: t(label) })) },
        { id: "actor", label: "admin.log.actor", field: "actor", kind: "person" },
        { id: "text", label: "admin.log.description", field: "description", kind: "text", words: true },
        { id: "address", label: "admin.log.address", field: "ip_address", kind: "text" },
      ]}
      heads={[{ label: "admin.log.date" }, { label: "admin.log.event" }, { label: "admin.log.description", kind: "opens" }, { label: "admin.log.actor", kind: "actor" }, { label: "admin.log.through" }, { label: "admin.log.address" }]}
      read={async (on, asked) => {
        const answer = await adminApi.log("admin", { ...asked, eventName: on.event?.value ?? "", query: on.text?.value ?? "", actorIpAddress: on.address?.value ?? "" });
        setHidden(Boolean(answer.addressesHidden));
        return {
          next: answer.nextPageToken,
          lines: answer.items.flatMap((activity) => activity.events.map((act, at) => {
            const all = facts(activity, act);
            return { id: `${activity.id.uniqueQualifier}-${at}`, facts: all, cells: all.map(([, value]) => value) };
          })),
        };
      }} />
  );
}
