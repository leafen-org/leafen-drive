// The setup cards above Home and My Drive: each with its action and a way to
// close it, the group shown in full or in short, and "remind me later" to put
// it away for now.
import { useServiceAnswers } from "@leafen/shared-web/serverServices";
import { useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import type { About } from "../api";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu } from "../Menu";
import { useDriveActions } from "../drives/driveActions";
import { leaveFor, openPlace } from "../shell/openPlace";
import type { Setup } from "../settingsWire.generated";
import { useDrive } from "../state";
import { whyNoFiles } from "./noFiles";
import { useSetupDone, type SetupStep } from "./setup";

type Card = { id: SetupStep; title: MessageKey; body: MessageKey; action: MessageKey; icon: "share" | "sharedDrive" | "word" | "move"; run: () => void; leads?: boolean; /** Its action isn't theirs to take: the button is dimmed, as the line of the New menu that does the same. */ barred?: boolean };

/** The help menu's first line: how far the setup is, and hiding or showing its guide; null once every card is closed. */
export function useSetupLine(): { percent: number; hidden: boolean; toggle: () => void } | null {
  const { about, settings: { setup }, saveSetup } = useDrive();
  useSetupDone(about, setup, saveSetup);
  const steps = stepsOf(about, useServiceAnswers("office"));
  if (!steps.some((step) => isLeft(setup, step))) return null;
  const hidden = isAway(setup);
  return { percent: percentOf(setup, steps), hidden, toggle: () => saveSetup({ hidden: !hidden, laterTime: "" }) };
}

/** The steps the guide has for the person: an administrator's, and those of what they may make and the server has on. */
const stepsOf = (about: About, office: boolean): SetupStep[] =>
  [...(about.leafenOrganization?.administrator === true ? ["import" as const] : []), "share", ...(about.canCreateDrives !== false ? ["shared-drive" as const] : []), ...(office ? ["office" as const] : [])];
const isLeft = (setup: Setup, step: SetupStep) => !setup.done.includes(step) && !setup.closed.includes(step);
/** Whether the guide is out of sight for now: hidden, or put away until later. */
const isAway = (setup: Setup) => setup.hidden || Date.parse(setup.laterTime ?? "") > Date.now();
/** How far the setup is: a tenth before any step is done, the rest shared by the steps. One closed isn't done. */
const percentOf = (setup: Setup, steps: SetupStep[]) => Math.round(10 + (90 * steps.filter((step) => setup.done.includes(step)).length) / steps.length);

export function SetupCards() {
  const { about, settings: { setup, organization }, saveSetup } = useDrive();
  const { create: makeDrive } = useDriveActions();
  const [menu, setMenu] = useState<{ end: number; y: number; id: SetupStep } | null>(null);
  const steps = stepsOf(about, useServiceAnswers("office"));
  const all: Card[] = [
    // An administrator is told first of bringing the organization's files in from another drive: the admin console's data migration, in a tab of its own.
    ...(steps.includes("import") ? [{ id: "import", title: "setup.import.title", body: "setup.import.body", action: "setup.import.action", icon: "move", run: () => openPlace("/drive/ac/data/migration"), leads: true } as const] : []),
    { id: "share", title: "setup.share.title", body: "setup.share.body", action: "setup.share.action", icon: "share", run: () => document.getElementById("drive-file-input")?.click(), barred: whyNoFiles(organization) !== null },
    // One who may not make shared drives, as a guest, isn't told to.
    ...(steps.includes("shared-drive") ? [{ id: "shared-drive", title: "setup.sharedDrive.title", body: "setup.sharedDrive.body", action: "setup.sharedDrive.action", icon: "sharedDrive", run: makeDrive } as const] : []),
    // The office's card while the server has the office on (shared-web serverServices.ts).
    ...(steps.includes("office") ? [{ id: "office", title: "setup.office.title", body: "setup.office.body", action: "setup.office.action", icon: "word", run: () => leaveFor("/office/document"), leads: true } as const] : []),
  ];
  const cards = all.filter((card) => isLeft(setup, card.id));
  if (!cards.length || isAway(setup)) return null;
  const percent = percentOf(setup, steps);
  const { short } = setup;
  // Short, two stay and the rest are counted.
  const shown = short ? cards.slice(0, 2) : cards;
  return (
    <section className="setup">
      <div className="setup-head">
        <span className="setup-progress" style={{ ["--done" as string]: `${percent}%` }} aria-hidden />
        <span className="grow">{t("setup.title", { percent })}</span>
        <button className="text-button" onClick={() => saveSetup({ laterTime: new Date(Date.now() + 7 * 86400000).toISOString() })}>
          {t("setup.remind")}
        </button>
      </div>
      {shown.map((card) => (
        <div key={card.id} className="setup-card">
          <span className={`setup-icon setup-${card.id}`}>{card.icon === "word" ? <KindIcon kind="word" size={24} /> : <Icon name={card.icon} size={24} />}</span>
          <div className="grow">
            <div className="setup-title">{t(card.title)}</div>
            <div className="muted">{t(card.body)}</div>
          </div>
          {/* A card that leads somewhere is done as it is taken; a file's, or a shared drive's, once there is one (setup.ts). */}
          <button className="text-button primary" disabled={card.barred} onClick={() => (card.leads && saveSetup({ done: [card.id] }), card.run())}>
            {t(card.action)}
          </button>
          <button
            className="icon-button"
            aria-label={t("setup.more")}
            aria-description={t(card.title)}
            aria-haspopup="menu"
            aria-expanded={menu?.id === card.id}
            onClick={(event) => {
              const box = event.currentTarget.getBoundingClientRect();
              setMenu({ end: endOf(box), y: box.bottom, id: card.id });
            }}
          >
            <Icon name="more" size={24} />
          </button>
        </div>
      ))}
      {cards.length > 2 && (
        <div className="setup-foot">
          <button className="setup-toggle" onClick={() => saveSetup({ short: !short })}>
            <Icon name={short ? "down" : "up"} size={18} /> {short ? t("setup.expand", { count: cards.length - 2 }) : t("setup.collapse")}
          </button>
        </div>
      )}
      {menu && (
        <Menu
          items={[{ label: t("setup.dismiss"), onSelect: () => saveSetup({ closed: [menu.id] }) }]}
          end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("setup.more")} className="setup-menu"
        />
      )}
    </section>
  );
}
