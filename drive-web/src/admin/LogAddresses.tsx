// Whether the logs keep the IP address each thing was done from, over the two
// that do — what was done with files and what administrators did —, turned on
// and off here for both at once, with since when they have been kept. Where
// everyone comes from one address, as behind a container's port mapping, it
// says that they would tell no one from another.
import { useState } from "react";
import { formatFull } from "../format";
import { t } from "../i18n";
import { adminApi } from "./adminApi";
import { logAddresses } from "./schema";
import { bareId, effective, failed, type ScreenProps } from "./useAdmin";

export function LogAddresses({ data, reload, notify, hidden }: Pick<ScreenProps, "data" | "reload" | "notify"> & { hidden: boolean }) {
  // What was just chosen shows at once, till the settings are read again.
  const [chosen, setChosen] = useState<{ on: boolean; over: unknown } | null>(null);
  const kept = effective(data, bareId(data.root), logAddresses.type);
  const on = chosen && chosen.over === data.policies ? chosen.on : Boolean(kept.enabled);
  const since = String(kept.enabledTime ?? "");
  const turn = (next: boolean) => {
    setChosen({ on: next, over: data.policies });
    adminApi.setPolicy(bareId(data.root), logAddresses.type, { enabled: next }).then(() => {
      notify(t("admin.saved"));
      reload("policies");
    }, (error) => {
      setChosen(null);
      failed(notify)(error);
    });
  };
  return (
    <div className="ac-log-addresses">
      <label className="ac-choice">
        <input type="checkbox" checked={on} onChange={(event) => turn(event.target.checked)} />
        <span>
          {t(logAddresses.title)}
          <span className="ac-choice-body">{on && since ? t("admin.log.addressesSince", { date: formatFull(since) }) : t("admin.log.addressesOff")}</span>
          {hidden && <span className="ac-choice-body warn">{t("admin.log.addressesHidden")}</span>}
        </span>
      </label>
    </div>
  );
}

/** An event's address as a log shows it: one everyone behind the same port mapping has says so. */
export const addressShown = ({ ipAddress, ipAddressHidden }: { ipAddress?: string; ipAddressHidden?: boolean }): string =>
  ipAddress ? (ipAddressHidden ? t("admin.log.addressHidden", { address: ipAddress }) : ipAddress) : "";
