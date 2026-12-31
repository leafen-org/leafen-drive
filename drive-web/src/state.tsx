// What every screen of the drive shares: who is signed in and their My
// Drive, their settings, the notices at the foot of the page, the dialog
// open over it, the details pane, starting uploads (files/uploads.ts keeps
// them), and a tick that tells the lists to read again after a change.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { languageKnown } from "@leafen/shared-web/languageKnown";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ApiError, notReachedBy, saidOf } from "./refusals";
import { api, type About, type DriveFile, type Settings, type SettingsChange, type SharedDrive } from "./api";
import { keepSetup, withSetup } from "./files/setup";
import type { SetupChange } from "./settingsWire.generated";
import type { Sent } from "./files/dropped";
import { uploadInto } from "./files/uploading";
import { UploadOptions } from "./files/uploadOptions";
import type { DecidingApp } from "./refusals";
import { sentences, t } from "./i18n";
import { announce } from "./shell/announcing";
import { lookSoon, onRenamedHere, onSent } from "./offline/offline";
import { onceSeen, sentSaid, sentShown } from "./offline/sentSaid";
import { endedUploadsOf, uploadAgainInto } from "./files/uploads";
import { hearStopped, personNow } from "./asPerson";
import { edited, fileEdits } from "./files/shown";
import { followChanges, useHeard, useLostHeard } from "./files/following";
import { listed, namesTogether } from "./i18n/joined";
import { toldInWindow } from "./shell/noticePlace";

/** The details pane's tabs. */
export type DetailsTab = "details" | "activity" | "approvals";
/** A folder the page can't show: gone for good, an app's that says who sees it, or one to ask for. */
export type ClosedFolder = { id: string; gone?: boolean; app?: DecidingApp };

/** A notice and what it offers; `redo` does again what its Undo took back; `at` is the drive's place one goes to, for a page these screens are framed in (views/Framed.tsx). */
export type Toast = { id: number; text: string; actions?: ToastAction[]; /** Told in a window that has its notices at its foot (shell/noticePlace.ts). */ inWindow?: boolean };
export type ToastAction = { label: string; run: () => void; redo?: () => void; at?: string };


type Drive = {
  about: About;
  settings: Settings;
  saveSettings: (patch: Omit<SettingsChange, "setup">) => Promise<void>;
  /** Changes the person's guide to setting the drive up (files/setup.ts). */
  saveSetup: (change: SetupChange) => void;
  toasts: Toast[];
  notify: (text: string, actions?: Toast["actions"]) => void;
  dismiss: (id: number) => void;
  /** Shows the last notice again (⌥G then K). */
  repeatLast: () => void;
  /** Runs what a notice offers, and lets the notice go. */
  runToast: (toast: Toast, action: ToastAction) => void;
  /** Runs the last notice's Undo (⌘Z), once. */
  undoLast: () => void;
  /** Keeps an undo for ⌘Z of an action nothing is told of, as making a folder. */
  keepUndo: (run: () => void, redo?: () => void) => void;
  /** Does again what was undone last (⌘Y), until something else is done. */
  redoLast: () => void;
  fail: (error: unknown) => void;
  dialog: ReactNode;
  openDialog: (dialog: ReactNode) => void;
  /** Opens a dialog that closed as it was answered, what it asked for refused since: where another is open by now, not over it. */
  reopenDialog: (dialog: ReactNode) => void;
  closeDialog: () => void;
  detailsOpen: boolean;
  setDetailsOpen: (open: boolean) => void;
  detailsTab: DetailsTab;
  setDetailsTab: (tab: DetailsTab) => void;
  /** The one part of the details the pane was opened for, unfolded alone: what limits the item. */
  /** The part the pane was opened for, one of its own each time it is asked for. */
  detailsPart: { readonly name: "limits" } | null;
  setDetailsPart: (part: "limits" | null) => void;
  /** All that is picked in the list. */
  picked: DriveFile[];
  setPicked: (files: DriveFile[]) => void;
  focused: DriveFile | null;
  setFocused: (file: DriveFile | null) => void;
  /** The folder the page lists, which the details pane tells of when nothing in it is picked; null for other lists. */
  place: Place | null;
  setPlace: (place: Place | null) => void;
  /** The folder of the address the person has no access to, which its page asks for. */
  closedFolder: ClosedFolder | null;
  setClosedFolder: (closed: ClosedFolder | null) => void;
  /** The shared drive the page shows a folder of, if it is in one. */
  currentDrive: SharedDrive | null;
  setCurrentDrive: (drive: SharedDrive | null) => void;
  layout: "list" | "grid";
  setLayout: (layout: "list" | "grid") => void;
  tick: number;
  refresh: () => void;
  /** How many times items went out of the person's reach elsewhere, for a screen showing one to read it again on (following.ts). */
  lost: number;
  /** What isn't a list of items reads again after a change the lists showed by themselves: the folders' tree, the shared drives. */
  aside: number;
  refreshAside: () => void;
  uploadFiles: (sent: Sent, parent: string) => void;
};

/** A folder listed: My Drive (root), a shared drive's top, or a folder in one. */
export type Place = { id: string; name: string; root?: boolean; drive?: boolean; /** The person may put nothing in it. */ shut?: boolean; /** The folder itself, whose details the pane shows while nothing in it is picked. */ folder?: DriveFile;
  /** Reached in what others shared, outside one's My Drive. */ received?: boolean };

const DriveContext = createContext<Drive | null>(null);

/** The drive where one is open, as useDrive, and null where none is: a page read with no sign-in. */
export const useDriveIfAny = (): Drive | null => useContext(DriveContext);

export function useDrive(): Drive {
  const drive = useContext(DriveContext);
  if (!drive) throw new Error("useDrive outside DriveProvider");
  return drive;
}

let nextId = 1;

/** Whether the window is at most so wide, and the same followed as the window changes. */
const atMost = (width: number) => following(`(max-width: ${width}px)`);

function following(asked: string) {
  const is = () => window.matchMedia(asked).matches;
  const watch = (change: () => void) => {
    const query = window.matchMedia(asked);
    query.addEventListener("change", change);
    return () => query.removeEventListener("change", change);
  };
  return { is, use: () => useSyncExternalStore(watch, is) };
}

/** A phone's width, as styles-phone.css has it. */
export const usePhone = atMost(600).use;

/** Whether what points here is a finger, which has no files to drop. */
export const useFinger = following("(pointer: coarse)").use;

/** A window with no room for the comments beside a file, which come up from its foot instead, as preview/narrow.css has it. */
export const useCommentsUnder = atMost(799).use;

/** A window where the details take the page's place, as styles-views.css has it: the list would have less than 350 beside them. */
export const { is: detailsCover, use: useDetailsCover } = atMost(700);

const noRoomForPlaces = atMost(900), noRoomBesideDetails = atMost(959);
/** Whether the places fold into a button in the head: the page has no room beside them, or the list less than 350 between them and the details. */
export function usePlacesFolded(detailsOpen: boolean): boolean {
  const alone = noRoomForPlaces.use(), beside = noRoomBesideDetails.use();
  return alone || (detailsOpen && beside);
}

/** How long after something changed the storage used is read again, with whatever else changed meanwhile. */
const USED_AGAIN_MS = 800;

type AboutNow = Pick<About, "storageQuota" | "leafenRequestsWaiting">;

/** What the person's storage holds, and how many requests wait for their answer, kept up with what is done here and what is heard of from elsewhere (`seen`). */
function useAboutNow(first: About, seen: string): AboutNow {
  const [about, setAbout] = useState<AboutNow>(() => ({ storageQuota: first.storageQuota, leafenRequestsWaiting: first.leafenRequestsWaiting }));
  const before = useRef(seen);
  const waits = useRef<number | undefined>(undefined);
  useEffect(() => {
    if (before.current === seen) return;
    before.current = seen;
    waits.current ??= window.setTimeout(() => {
      waits.current = undefined;
      void api.aboutNow().then((read) => setAbout((now) => (JSON.stringify(now) === JSON.stringify(read) ? now : read)), () => undefined);
    }, USED_AGAIN_MS);
  }, [seen]);
  useEffect(() => () => (window.clearTimeout(waits.current), void (waits.current = undefined)), []);
  return about;
}

export function DriveProvider({ about: first, initialSettings, children }: { about: About; initialSettings: Settings; children: ReactNode }) {
  const [settings, setSettings] = useState(initialSettings);
  // Screens in Korean offer making Hangul files from then on, which the server keeps — and has for an account in Korean:
  // by the language the person reads in, not the browser's a new device's first page starts in before it is read.
  const hangulUnsaid = settings.hangulFiles === null;
  useEffect(() => {
    if (!hangulUnsaid) return;
    void languageKnown().then((language) => (language.startsWith("ko") ? api.saveSettings({ hangulFiles: true }).then(setSettings) : undefined)).catch(() => undefined);
  }, [hangulUnsaid]);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [dialog, setDialog] = useState<ReactNode>(null);
  // The pane stays as it was left, beside the list; where it covers the page, a page opens without it.
  const [detailsOpen, setDetailsOpenState] = useState(() => !detailsCover() && localStorage.getItem("leafen:drive:details") === "open");
  const [detailsPart, keepDetailsPart] = useState<{ name: "limits" } | null>(null);
  const setDetailsPart = useCallback((name: "limits" | null) => keepDetailsPart(name && { name }), []);
  const setDetailsOpen = useCallback((open: boolean) => {
    if (!open) keepDetailsPart(null);
    if (!detailsCover()) localStorage.setItem("leafen:drive:details", open ? "open" : "closed");
    setDetailsOpenState(open);
  }, []);
  const [currentDrive, setCurrentDrive] = useState<SharedDrive | null>(null);
  // The tab it was left at comes back too, on whatever it tells of next; approvals, which not every item has, as the one beside them.
  const [detailsTab, setDetailsTabState] = useState<DetailsTab>(() => (localStorage.getItem("leafen:drive:details-tab") === "activity" ? "activity" : "details"));
  const setDetailsTab = useCallback((tab: DetailsTab) => {
    localStorage.setItem("leafen:drive:details-tab", tab === "details" ? "details" : "activity");
    setDetailsTabState(tab);
  }, []);
  const [focused, setFocused] = useState<DriveFile | null>(null);
  const [picked, setPicked] = useState<DriveFile[]>([]);
  const [place, setPlace] = useState<Place | null>(null);
  const [closedFolder, setClosedFolder] = useState<ClosedFolder | null>(null);
  const [layout, setLayoutState] = useState<"list" | "grid">(() => (localStorage.getItem("leafen:drive:layout") === "grid" ? "grid" : "list"));
  const [tick, setTick] = useState(0);
  const [aside, setAside] = useState(0);
  const aboutNow = useAboutNow(first, `${tick} ${aside} ${useHeard(false)}`);
  const about = useMemo(() => ({ ...first, ...aboutNow }), [first, aboutNow]);
  const timers = useRef(new Map<number, number>());

  const dismiss = useCallback((id: number) => {
    setToasts((all) => all.filter((toast) => toast.id !== id));
    window.clearTimeout(timers.current.get(id));
    timers.current.delete(id);
  }, []);
  // What ⌘Z takes back, and what was last told, as it was: an action may keep an undo with nothing told.
  const last = useRef<Toast | null>(null);
  const told = useRef<Toast | null>(null);
  const undone = useRef<(() => void) | null>(null);
  // An action done again by ⌘Y tells only that: "작업 다시실행", its undo kept for ⌘Z.
  const redoing = useRef(false);
  // One notice at a time: a new one takes the place of the one before.
  const tell = useCallback((toast: Toast) => {
    told.current = toast;
    for (const timer of timers.current.values()) window.clearTimeout(timer);
    timers.current.clear();
    setToasts([{ ...toast, inWindow: toldInWindow() }]);
    timers.current.set(toast.id, window.setTimeout(() => dismiss(toast.id), 8000));
  }, [dismiss]);
  const notify = useCallback(
    (text: string, actions?: Toast["actions"]) => {
      const id = nextId++;
      last.current = { id, text, actions };
      if (actions?.some((action) => action.redo)) undone.current = null;
      const redone = redoing.current && Boolean(actions?.length);
      redoing.current = false;
      tell(redone ? { id, text: t("toast.redone") } : { id, text, actions });
    },
    [tell],
  );
  // The same words again, and nothing where nothing was told. Its undo comes with it only while that is what ⌘Z would take back:
  // with something else done since, the words would say one thing and the undo do another.
  const repeatLast = useCallback(() => {
    const was = told.current;
    if (!was) return;
    const id = nextId++;
    const stands = last.current?.id === was.id;
    if (last.current && stands) last.current = { ...last.current, id };
    tell({ ...was, id, actions: stands ? was.actions : was.actions?.filter((action) => action.label !== t("toast.undo")) });
  }, [tell]);
  const runToast = useCallback((toast: Toast, action: ToastAction) => {
    // An undo is said to a screen reader as it is being done, and told of once done; anything else a notice offers leaves ⌘Z what it takes back.
    const undo = action.label === t("toast.undo");
    if (undo && last.current?.id === toast.id) last.current = null;
    dismiss(toast.id);
    if (undo) announce(t("announce.undoing"), true);
    action.run();
    if (action.redo) undone.current = action.redo;
    if (undo) notify(t("toast.undone"));
  }, [dismiss, notify]);
  const undoLast = useCallback(() => {
    const toast = last.current;
    const undo = toast?.actions?.find((action) => action.label === t("toast.undo"));
    if (toast && undo) runToast(toast, undo);
  }, [runToast]);
  const keepUndo = useCallback((run: () => void, redo?: () => void) => {
    last.current = { id: nextId++, text: "", actions: [{ label: t("toast.undo"), run, redo }] };
    undone.current = null;
  }, []);
  const redoLast = useCallback(() => {
    const redo = undone.current;
    undone.current = null;
    if (!redo) return;
    redoing.current = true;
    redo();
  }, []);
  const fail = useCallback((error: unknown) => notify(error instanceof ApiError || notReachedBy(error) ? saidOf(error) : t("toast.failed", { message: saidOf(error) })), [notify]);
  const refresh = useCallback(() => {
    setTick((value) => value + 1);
    lookSoon();
  }, []);
  const refreshAside = useCallback(() => {
    setAside((value) => value + 1);
    lookSoon();
  }, []);
  // What is done to an item shows in its details as in the lists; one gone from every list leaves them too.
  useEffect(() => fileEdits.listen((edit) => setFocused((now) => now && (edit([now], "", false)?.length === 0 ? null : edited(now, edit)))), []);
  // And what is done elsewhere, as the server says it.
  useEffect(() => followChanges(refreshAside), [refreshAside]);
  const lost = useLostHeard();
  // What was going up or being done as the sign-in changed, told of on the next person's screen without its names.
  useEffect(() => hearStopped(({ files, items }) => {
    notify(sentences([files > 0 && t("upload.signInChanged", { count: files }), items > 0 && t("work.signInChanged", { count: items })]));
  }), [notify]);
  // What the server's ending of their sign-in kept from going up, told by name as they are back, with the way to send it again.
  useEffect(() => {
    const ended = endedUploadsOf(personNow());
    if (!ended) return;
    const named = ended.names.map(fileNameInLine);
    const names = named.length > 3 ? t("upload.namesMore", { names: listed(named.slice(0, 3)), count: named.length - 3 }) : namesTogether(named);
    notify(t("upload.endedNotSent", { count: ended.count, names }), [{ label: t("upload.again"), run: () => uploadAgainInto(ended.parent, about.rootFolderId) }]);
  }, [notify]); // eslint-disable-line react-hooks/exhaustive-deps
  // What was made and changed without the server, told of as it gets there.
  useEffect(() => {
    onSent({ each: refresh, all: (sent) => onceSeen(sent, (all) => notify(sentSaid(all), sentShown(all, about.rootFolderId))) });
  }, [notify, refresh, about.rootFolderId]);
  useEffect(() => onRenamedHere(refresh), [refresh]);
  const setLayout = useCallback((next: "list" | "grid") => {
    localStorage.setItem("leafen:drive:layout", next);
    setLayoutState(next);
  }, []);
  const saveSettings = useCallback(
    async (patch: Omit<SettingsChange, "setup">) => {
      setSettings((now) => ({ ...now, ...patch }));
      try {
        setSettings(await api.saveSettings(patch));
      } catch (error) {
        fail(error);
      }
    },
    [fail],
  );
  const saveSetup = useCallback((change: SetupChange) => {
    setSettings((now) => withSetup(now, change));
    keepSetup(change, fail);
  }, [fail]);
  const uploadFiles = useCallback(
    (sent: Sent, parent: string) =>
      uploadInto(sent, parent, { refresh, fail, ask: (one, answer) => setDialog(<UploadOptions one={one} onAnswer={answer} />) }),
    [refresh, fail],
  );

  const value = useMemo<Drive>(
    () => ({
      about,
      settings,
      saveSetup,
      saveSettings,
      toasts,
      notify,
      dismiss,
      repeatLast,
      runToast,
      undoLast,
      keepUndo,
      redoLast,
      fail,
      dialog,
      openDialog: setDialog,
      reopenDialog: (again) => setDialog((now: ReactNode) => now ?? again),
      closeDialog: () => setDialog(null),
      detailsOpen,
      setDetailsOpen,
      detailsTab,
      setDetailsTab,
      detailsPart,
      setDetailsPart,
      picked,
      setPicked,
      focused,
      setFocused,
      place,
      setPlace,
      closedFolder,
      setClosedFolder,
      currentDrive,
      setCurrentDrive,
      layout,
      setLayout,
      tick,
      refresh,
      lost,
      aside,
      refreshAside,
      uploadFiles,
    }),
    [
      about, settings, saveSettings, saveSetup, toasts, notify, dismiss, repeatLast, runToast, undoLast, keepUndo, redoLast, fail, dialog, detailsOpen, detailsTab, detailsPart,
      picked, focused, place, closedFolder, currentDrive, layout, setLayout, tick, refresh, lost, aside, refreshAside, uploadFiles,
    ],
  );
  return <DriveContext.Provider value={value}>{children}</DriveContext.Provider>;
}
