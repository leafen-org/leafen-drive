// How far the person's setup of the drive is: the steps they did, those they
// closed, and how they have the guide shown, kept with their account
// (settings.setup), so it goes on wherever they sign in. A step that leads to
// a page is done once it is taken; one that asks for a file or a shared drive
// once there is one, however it came to be: chosen and not sent, or sent and
// refused, nothing was done. That of sharing files is done too once people are
// given something, a shared drive among them. One closed is put away and not done.
import { useEffect } from "react";
import { unreached } from "@leafen/shared-web/offlineMade";
import { api, type About } from "../api";
import { personNow } from "../asPerson";
import type { Settings, Setup, SetupChange } from "../settingsWire.generated";

export type SetupStep = Setup["done"][number];
const STEPS: SetupStep[] = ["import", "share", "shared-drive", "office"];

/** Told as a step is done where the guide isn't at hand, as in an upload. */
const DID = "leafen:drive:setup-done";
export const setupDone = (step: SetupStep): void => void window.dispatchEvent(new CustomEvent(DID, { detail: step }));

/** The settings with a change to the guide, as the server makes it: steps are added to those before. */
export const withSetup = (settings: Settings, { done = [], closed = [], ...shown }: SetupChange): Settings => {
  const { setup } = settings;
  return { ...settings, setup: { ...setup, ...shown, done: [...new Set([...setup.done, ...done])], closed: [...new Set([...setup.closed, ...closed])] } };
};

type Failed = (error: unknown) => void;
/** What couldn't be kept as the drive wasn't reached, and whose. */
let unsent: { person: string; change: SetupChange; fail: Failed } | null = null;
let next = 0;
/** How often it is sent again while the network is there and the drive isn't. */
const AGAIN_MS = 20_000;

/**
 * Keeps a change to the guide with the account. Without the server it goes once there is one again, with nothing said: a
 * home first opened offline finds steps done that nobody pressed anything for, and told of a failure.
 */
export function keepSetup(change: SetupChange, fail: Failed): void {
  const person = personNow();
  api.saveSettings({ setup: change }).catch((error: unknown) => {
    if (!unreached(error)) return fail(error);
    const before = unsent?.person === person ? unsent.change : {};
    const both = (steps: "done" | "closed") => [...new Set([...(before[steps] ?? []), ...(change[steps] ?? [])])];
    unsent = { person, change: { ...before, ...change, done: both("done"), closed: both("closed") }, fail };
    window.clearTimeout(next);
    next = window.setTimeout(sendAgain, AGAIN_MS);
  });
}

function sendAgain(): void {
  if (!unsent || navigator.onLine === false) return;
  const { person, change, fail } = unsent;
  unsent = null;
  if (person === personNow()) keepSetup(change, fail);
}
window.addEventListener("online", sendAgain);

/** Keeps the steps the person did, wherever and whenever they did them: those told of (setupDone), and what the drive shows they did. */
export function useSetupDone(about: About, setup: Setup, save: (change: SetupChange) => void): void {
  const { done, closed } = setup;
  useEffect(() => {
    const did = (event: Event) => {
      const step = (event as CustomEvent<SetupStep>).detail;
      if (!done.includes(step)) save({ done: [step] });
    };
    window.addEventListener(DID, did);
    return () => window.removeEventListener(DID, did);
  }, [done, save]);
  const has = Number(about.storageQuota.usage) > 0 && !done.includes("share");
  useEffect(() => {
    if (has) setupDone("share");
  }, [has]);
  // A shared drive they run, whoever and wherever made it, asked about once while its step is there.
  const asks = about.canCreateDrives !== false && !done.includes("shared-drive") && !closed.includes("shared-drive");
  useEffect(() => {
    if (asks) void runsDrive(about.user.permissionId).then((runs) => runs && setupDone("shared-drive"), () => undefined);
  }, [asks, about.user.permissionId]);
  useEffect(() => {
    const before = keptByBrowser();
    if (before && !done.length && !closed.length && !setup.hidden && !setup.laterTime) save(before);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
}

/** What this browser kept before the account did, read once: whose it was isn't said, so whoever opens the drive first goes on from it. */
function keptByBrowser(): SetupChange | null {
  const key = "leafen:drive:setup", text = localStorage.getItem(key);
  if (text === null) return null;
  localStorage.removeItem(key);
  try {
    const { closed = [], later = 0, hidden = false } = JSON.parse(text) as { closed?: string[]; later?: number; hidden?: boolean };
    return { closed: STEPS.filter((step) => closed.includes(step)), hidden, laterTime: later > Date.now() ? new Date(later).toISOString() : "" };
  } catch {
    return null;
  }
}

let asked: { person: string; answer: Promise<boolean> } | null = null;
function runsDrive(person = ""): Promise<boolean> {
  if (asked?.person !== person) {
    // Whoever runs one may put a folder of another drive in it (api.ts driveTops).
    const answer = api.driveTops().then(({ items }) => items.some((drive) => drive.capabilities?.canAddFolderFromAnotherDrive));
    asked = { person, answer };
    answer.catch(() => (asked = null));
  }
  return asked!.answer;
}
