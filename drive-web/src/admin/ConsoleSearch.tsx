// The console's search, in its head: people and groups by name or address, the
// settings by what they are called, each opening its page.
import { useEffect, useId, useMemo, useState } from "react";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { offeredFor, type FoundFor } from "@leafen/shared-web/foundFor";
import { foundByName, isNamedSo, soNamedFirst } from "@leafen/shared-web/soNamed";
import { t } from "../i18n";
import { Icon, type IconName } from "../icons";
import { adminApi } from "./adminApi";
import { useFoundOpen } from "./foundOpen";
import { called } from "./parts";
import { useSettled } from "../shell/settled";
import { everySection } from "./schema";
import { unitName, type AdminData } from "./useAdmin";

type Found = { path: string; name: string; kind: string; icon: IconName };

/** The console's own places and settings whose names hold a text. */
function places(data: AdminData, text: string): Found[] {
  const settings = everySection.flatMap(({ section, path }) =>
    [section.title, ...section.groups.map((group) => group.title)].map((title): Found => ({ path, name: t(title), kind: t(section.title), icon: "settings" })));
  const rest: Found[] = ([["users", "admin.users", "people"], ["groups", "admin.groups", "people"], ["orgunits", "admin.units", "people"], ["targetaudiences", "admin.audiences.title", "people"],
    ["list/shareddrives", "admin.sharedDrives", "workspaces"], ["drive/transferownership", "admin.transfer.title", "drive"], ["managedsettings/outsideeditors", "admin.outside.title", "drive"],
    ["storage", "admin.section.storage", "cloud"], ["reporting/audit/admin", "admin.log.title", "list"], ["reporting/audit/drive", "admin.driveLog.title", "list"], ["reporting/audit/rules", "dlp.log.title", "list"],
    ["dataprotection", "dlp.title", "shield"], ["dataprotection/detectors", "dlp.detectors", "shield"], ["alertcenter", "dlp.alertCenter", "shield"], ["reports", "admin.reports.title", "shield"],
    ["guests", "admin.guests", "people"], ["trust", "trust.title", "shield"], ["retention", "vault.retention", "lock"], ["matters", "vault.matters", "lock"]] as const).map(([path, title, icon]) => ({ path, name: t(title), kind: "", icon }));
  const units = data.units.map((unit): Found => ({ path: "orgunits", name: unitName(data, unit), kind: t("admin.units"), icon: "people" }));
  const found = foundByName([...rest, ...settings, ...units], text, (each) => each.name);
  return found.filter((each, at) => found.findIndex((other) => other.path === each.path && other.name === each.name) === at).slice(0, 8);
}

export function ConsoleSearch({ data, open }: { data: AdminData; open: (path: string) => void }) {
  const [typed, setTyped] = useState("");
  const [read, setRead] = useState<FoundFor<Found> | null>(null);
  // Of the page's own places at once, and of people and groups once they are read: the one chosen by then stays chosen.
  const found = useMemo(() => offeredFor(read, typed, (one) => [one.name, one.kind]), [read, typed]);
  const [chosen, setChosen] = useState<string | null>(null);
  const nameOf = (one: Found) => `${one.path}${one.name}`;
  const at = Math.max(0, found?.findIndex((one) => nameOf(one) === chosen) ?? 0);
  const setAt = (next: number) => setChosen(found?.[next] ? nameOf(found[next]) : null);
  const { open: listing, setOpen: setListing, box, list: lines } = useFoundOpen(at);
  const list = useId();
  const text = useSettled(typed.trim());
  useEffect(() => {
    if (!listing || !text) return setRead(null);
    let live = true;
    const here = places(data, text), first = here[0] ? nameOf(here[0]) : null;
    setChosen(first);
    setRead({ words: text, all: here });
    Promise.all([adminApi.users({ text, most: 6 }), adminApi.groups({ text, most: 4 })]).then(([users, groups]) => {
      if (!live) return;
      const all = soNamedFirst([
        ...users.users.map((user): Found => ({ path: `users/${user.id}`, name: called(user), kind: user.primaryEmail, icon: "people" })),
        ...groups.groups.map((group): Found => ({ path: `groups/${encodeURIComponent(group.id)}`, name: group.name, kind: t("admin.groups"), icon: "people" })), ...here,
      ], text, (each) => [each.name, each.kind]);
      // One so named is what is meant, unless another was gone to meanwhile.
      if (isNamedSo(all[0]?.name, text) && !isNamedSo(here[0]?.name, text)) setChosen((now) => (now === null || now === first ? nameOf(all[0]!) : now));
      setRead({ words: text, all });
    }, () => undefined);
    return () => {
      live = false;
    };
  }, [listing, text, data]);
  const choose = (each: Found) => {
    setTyped("");
    setListing(false);
    open(each.path);
  };
  return (
    <div className="ac-search" role="search" {...box}>
      <Icon name="search" size={20} />
      <input value={typed} role="combobox" aria-expanded={Boolean(found)} aria-controls={list} aria-label={t("admin.search")} placeholder={t("admin.search")}
        onChange={(event) => (setTyped(event.target.value), setListing(true))} onClick={() => setListing(true)}
        onKeyDown={(event) => {
          if (imeComposing(event)) return;
          if (event.key === "Escape") return setListing(false);
          if (event.key === "ArrowDown") setListing(true);
          if (!found?.length) return;
          if (event.key === "ArrowDown" || event.key === "ArrowUp") {
            event.preventDefault();
            setAt((at + (event.key === "ArrowDown" ? 1 : found.length - 1)) % found.length);
          } else if (fieldEnter(event)) choose(found[at]);
        }} />
      {found && (
        <div className="ac-found" role="listbox" id={list} {...lines}>
          {found.length === 0 && <p className="muted">{t("admin.search.none")}</p>}
          {found.map((each, index) => (
            <button key={`${each.path}${each.name}`} role="option" aria-selected={index === at} className={index === at ? "current" : ""} onClick={() => choose(each)}>
              <Icon name={each.icon} size={20} /><span>{each.name}<br /><span className="muted small">{each.kind}</span></span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
