// What the drive does with items, as its menus, buttons and keys ask: each
// action that changes them shows it at once and asks the server after
// (doing.ts), then tells the person how it went.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import type { ListEdit } from "@leafen/shared-web/listPages";
import { openPlace } from "../shell/openPlace";
import { useMemo } from "react";
import { copyText } from "@leafen/shared-web/copyText";
import { api, downloadFrom, FOLDER, linkTo, SHORTCUT, type DriveFile } from "../api";
import { saidOf } from "../refusals";
import { PromptDialog } from "../dialogs/Dialog";
import { FolderPicker, type PickAsk } from "../dialogs/FolderPicker";
import { ShareDialog } from "../share/ShareDialog";
import { t } from "../i18n";
import { folderPath, go } from "../router";
import { framed } from "../framed";
import { useDrive } from "../state";
import { kindWord, notDone, told } from "./each";
import { announce } from "../shell/announcing";
import { eachShown, inBack, knownName, showMade, undoShown, type Becomes } from "./doing";
import { backAsTheyAre, knownFolders } from "./shown";
import { BlockDialog, ReportDialog } from "./Blocking";
import { useKeeping } from "./keeping";
import { useMaking } from "./making";
import { whyNoFiles } from "./noFiles";
import { editorsAvailable, openEditor, opensInEditor, pageOf } from "./editors";
import { openPreview } from "../preview/store";
import { pickWhenListed } from "./picking";
import { askedBefore, RiskDialog } from "./risky";
import { ToDrive } from "./ToDrive";
import { MoveAsk, movingAsk } from "./MoveAsk";
import { notHere, refusedMove } from "./goesInto";
import { brokenOf } from "./shortcuts";
import { ApplyLabels } from "../labels/ApplyLabels";
import { isHere, offlineNow } from "../offline/offline";
import type { Label } from "../labels/labelsApi";
import { ConnectApps } from "../dialogs/ConnectApps";
import { defaultAppFor, openInApp } from "./apps";
import { downloadFromHere, zipToDownload } from "./downloads";
import { leavingToApps } from "./appsOwn";

export type RowAction = "share" | "download" | "rename" | "star" | "trash" | "ask";

export function useActions() {
  const drive = useDrive();
  const { about, notify, fail, openDialog, refresh, refreshAside, setFocused, settings, keepUndo } = drive;
  const keeping = useKeeping();
  const making = useMaking();
  return useMemo(() => {
    const parentName = async (id: string | undefined) => (!id || id === about.rootFolderId ? t("nav.myDrive") : (knownName(id) ?? (await api.get(id)).name));
    // An undo, or a redo, shows as an action does; what it couldn't do is told: how many, and why the first couldn't.
    const undoing = (items: DriveFile[], becomes: (file: DriveFile) => Becomes, act: (file: DriveFile) => Promise<unknown>, back?: ListEdit<DriveFile>) =>
      void undoShown(items, becomes, act, refresh, back).then(({ done, failed }) => {
        refreshAside();
        if (failed.length) (done.length ? notify(notDone(failed)) : fail(failed[0].error));
      });
    const asIs = (file: unknown) => file as DriveFile;
    const placeOf = (folder: string) => ((at) => ({ label: t("toast.openFolder"), at, run: () => go(at) }))(folderPath(folder, about.rootFolderId));

    const actions = {
      /** Why the person makes no copies, as they make no files (noFiles.ts); null where they may. */
      noCopies: whyNoFiles(settings.organization),

      /** Connect more apps: those installed on the server the person hasn't connected, for a file those that open it. */
      connectApps(file?: DriveFile) {
        openDialog(<ConnectApps file={file} />);
      },

      newFolder(parent: string) {
        openDialog(
          <PromptDialog
            title={t("dialog.newFolder")}
            initial={t("dialog.untitledFolder")}
            action={t("dialog.create")}
            onSubmit={async (name) => {
              announce(t("announce.working"), true);
              const folder = await api.createFolder(name, parent);
              // Nothing is shown but to a screen reader, which hears it: the new folder is picked in the list, and ⌘Z puts it in the trash.
              announce(t("announce.created", { name: folder.name }));
              pickWhenListed(folder.id, parent);
              showMade([folder]);
              refreshAside();
              const put = (trashed: boolean) => () => undoing([folder], () => (trashed ? null : folder), (one) => api.trash(one.id, trashed));
              keepUndo(put(true), put(false));
            }}
          />,
        );
      },

      rename(file: DriveFile) {
        openDialog(
          <PromptDialog
            title={t("dialog.rename")}
            wide
            initial={file.name}
            action={t("dialog.ok")}
            select="stem"
            // The new name shows as the dialog closes, before the server has it.
            onSubmit={async (name) => {
              if (name === file.name) return;
              const named = (to: string) => (one: DriveFile) => ({ id: one.id, name: to });
              const rename = async () => {
                announce(t("announce.working"), true);
                const { done, failed } = await eachShown([file], named(name), (one) => api.update(one.id, { name }), { answered: asIs, refused: refresh });
                if (!done.length) return fail(failed[0].error);
                setFocused(done[0].result);
                refreshAside();
                notify(t("toast.renamed", { name: fileNameInLine(name), from: fileNameInLine(file.name) }), [
                  {
                    label: t("toast.undo"),
                    run: () => undoing([file], named(file.name), (one) => api.update(one.id, { name: file.name })),
                    redo: () => void rename(),
                  },
                ]);
              };
              void rename();
            }}
          />,
        );
      },

      /** Stars the items, or unstars them when all are starred: telling how many of what, with undo. */
      async star(files: DriveFile[], shown?: boolean) {
        const starred = !files.every((file) => file.starred);
        announce(t("announce.working"), true);
        const { done, failed } = await eachShown(files, (file) => ({ id: file.id, starred }), (file) => api.update(file.id, { starred }), { answered: asIs, refused: refresh });
        if (!done.length) return fail(failed[0].error);
        // The file a preview shows says so by its name, with no undo.
        if (shown) return notify(t(starred ? "toast.starredShown" : "toast.unstarredShown", { name: fileNameInLine(done[0].item.name) }));
        const said = t(starred ? "toast.starredSome" : "toast.unstarredSome", { what: kindWord(done.map(({ item }) => item)), count: done.length });
        notify(told(said, failed), [
          {
            label: t("toast.undo"),
            run: () => undoing(done.map(({ item }) => item), (item) => ({ id: item.id, starred: item.starred === true }), (item) => api.update(item.id, { starred: item.starred === true })),
            redo: () => void actions.star(files),
          },
        ]);
      },

      /** Takes items others shared out of the person's views: they stay shared, and come back when opened. */
      async removeFromView(files: DriveFile[]) {
        announce(t("announce.deleting", { what: kindWord(files), count: files.length }), true);
        const back = backAsTheyAre(files);
        const { done, failed } = await eachShown(files, (file) => ({ id: file.id, removedByMe: true }), (file) => api.update(file.id, { removedByMe: true }),
          { answered: asIs, refused: refresh });
        if (!done.length) return fail(failed[0].error);
        // Told as what they are: a folder, a file, or how many.
        const gone = done.map(({ item }) => item);
        const said = gone.length > 1 ? t("keep.takenOutCount", { count: gone.length }) : t(gone[0].mimeType === FOLDER ? "keep.takenOutFolder" : "toast.removed");
        notify(told(said, failed), [
          {
            label: t("toast.undo"),
            run: () => undoing(done.map(({ item }) => item), (item) => item, (item) => api.update(item.id, { removedByMe: false }), back),
            redo: () => void actions.removeFromView(files),
          },
        ]);
      },

      /** Gives folders a colour, the person's own: they show it at once, which is all there is to say. */
      async color(files: DriveFile[], folderColorRgb: string) {
        const { done, failed } = await eachShown(files, (file) => ({ id: file.id, folderColorRgb }), (file) => api.update(file.id, { folderColorRgb }),
          { answered: asIs, refused: refresh });
        refreshAside();
        if (!done.length) return fail(failed[0].error);
        if (failed.length) notify(notDone(failed));
      },

      /** Moves items into a folder as a drag or a paste does: asked first where it changes who reaches them. */
      async moveTo(files: DriveFile[], folder: DriveFile) {
        const going = files.filter((file) => file.parents?.[0] !== folder.id && file.id !== folder.id);
        if (!going.length) return;
        let question: PickAsk | null;
        try {
          question = await movingAsk(going, () => parentName(going[0].parents?.[0]), folder, about.rootFolderId);
        } catch (refused) {
          return fail(refused);
        }
        if (!question) return actions.moveNow(files, folder);
        openDialog(<MoveAsk question={question} onMove={() => void actions.moveNow(files, folder).catch(fail)} />);
      },

      /** Moves items into a folder once nothing is left to ask, telling the person and letting them undo it. */
      async moveNow(files: DriveFile[], folder: DriveFile) {
        const first = files[0];
        const going = files.filter((file) => file.parents?.[0] !== folder.id && file.id !== folder.id);
        if (!going.length) return;
        announce(t("announce.moving"), true);
        // Where they came from is told after, and read beside the move, not before it.
        const leaving = parentName(first.parents?.[0]).catch(() => "");
        const { done, failed } = await eachShown(going, (file) => ({ id: file.id, parents: [folder.id] }), (file) =>
          api.update(file.id, {}, { addParents: folder.id, removeParents: file.parents?.[0] ?? "" }).catch((error: unknown) => Promise.reject(refusedMove(file, error))), { answered: asIs, refused: refresh });
        refreshAside();
        const moved = done.map(({ item }) => item);
        if (!moved.length && failed.length) return fail(failed[0].error);
        const fromName = await leaving;
        const to = folder.id === about.rootFolderId ? t("nav.myDrive") : folder.name;
        // Into a shared drive it says its members reach them, and offers undo alone.
        const intoDrive = done.some(({ item, result }) => result.driveId && result.driveId !== item.driveId);
        const toName = fileNameInLine(to);
        const message = intoDrive
          ? t("toast.movedToDrive", { count: moved.length, to: toName })
          : moved.length === 1 && files.length === 1 ? t("toast.moved", { name: fileNameInLine(first.name), from: fileNameInLine(fromName), to: toName })
          : t("toast.movedCount", { count: moved.length, to: toName });
        // In this order: the way to the folder, then undo — but where only a shared drive's managers could take them out again.
        // Nor someone else's: taken out again, it would be the person's who took it and not its owner's.
        const stays = intoDrive && done.some(({ item, result }) => result.capabilities?.canMoveItemOutOfDrive === false || (!item.driveId && item.ownedByMe === false));
        notify(told(message, failed), stays ? [] : [
          ...(intoDrive ? [] : [placeOf(folder.id)]),
          {
            label: t("toast.undo"),
            run: () =>
              undoing(moved.filter((file) => file.parents?.[0]), (file) => ({ id: file.id, parents: file.parents }), (file) =>
                api.update(file.id, {}, { addParents: file.parents?.[0] ?? "", removeParents: folder.id })),
            redo: () => void actions.moveNow(files, folder).catch(fail),
          },
        ]);
      },

      move(files: DriveFile[]) {
        const first = files[0];
        const from = first.parents?.[0];
        // The dialog opens at once where the folder they're in is known to the screens, as it is in its own list.
        const known = !from || from === about.rootFolderId ? t("nav.myDrive") : knownName(from);
        const open = (fromName: string) =>
          openDialog(
            <FolderPicker
              title={files.length === 1 ? t("dialog.move", { name: fileNameInLine(first.name) }) : t("dialog.moveCount", { count: files.length })}
              current={from ? { id: from, name: fromName, driveId: first.driveId } : undefined}
              action={t("dialog.moveHere")}
              exclude={files.map((file) => file.id)}
              moved={files.filter((file) => file.mimeType === FOLDER).map((file) => file.id)}
              notHere={(folder) => notHere(files, folder)}
              // The dialog closes as the move shows, the server asked after; a folder going into a shared drive is asked about first, the window closed.
              onPick={async (folder) => {
                if (!folder.driveId || folder.driveId === first.driveId || !files.some((file) => file.mimeType === FOLDER)) return void inBack(actions.moveNow(files, folder).catch(fail));
                const drive = folder.id === folder.driveId ? folder.name : (knownFolders.get(folder.driveId)?.name ?? folder.name);
                window.setTimeout(() => openDialog(<ToDrive drive={drive} files={files} onMove={() => void actions.moveNow(files, folder).catch(fail)} />));
              }}
              ask={(folder) => movingAsk(files, async () => fromName, folder, about.rootFolderId, true)}
              cancelled={framed ? undefined : t("toast.moveCancelled")}
            />,
          );
        if (known !== undefined) open(known);
        else void parentName(from).then(open, fail);
      },

      /** One file straight to the person's disk; a folder, or several items, as one zip made as it comes. */
      async download(files: DriveFile[], warned = false) {
        // Files that may harm are downloaded once the person says so.
        const risky = askedBefore(files);
        if (risky.length && !warned) return openDialog(<RiskDialog files={risky} onDownload={() => void actions.download(files, true)} />);
        const ids = files.map((file) => (file.mimeType === SHORTCUT && file.shortcutDetails ? file.shortcutDetails.targetId : file.id));
        const kind = files[0]?.mimeType === SHORTCUT ? files[0].shortcutDetails?.targetMimeType : files[0]?.mimeType;
        try {
          if (offlineNow().away && ids.length === 1 && isHere(ids[0])) return await downloadFromHere({ ...files[0], id: ids[0] });
          if (ids.length === 1 && kind !== FOLDER) return downloadFrom(await api.contentLink(ids[0]), files[0].name);
          // Zipped first, its line at the page's foot.
          const archive = await zipToDownload(ids.length, (signal) => api.archive(ids, signal), (error) => saidOf(error));
          if (archive?.leftOut) notify(t("toast.zipLeftOut", { count: archive.leftOut }));
        } catch (error) {
          fail(error);
        }
      },

      /** Opens the share dialog of an item, or of several at once; a shortcut's is its target's. */
      share(given: DriveFile | DriveFile[], request?: string) {
        const files = Array.isArray(given) ? given : [given];
        const shared = files.map((file) => (file.mimeType === SHORTCUT && file.shortcutDetails ? api.get(file.shortcutDetails.targetId) : file));
        void Promise.all(shared).then((targets) => openDialog(<ShareDialog files={targets} request={request} />), fail);
      },

      /** Asks for access to a folder the person sees the name of alone. */
      askAccess(file: DriveFile) {
        void api.requestAccess(file.id, "writer", "").then(() => notify(t("access.asked")), fail);
      },

      report(file: DriveFile) {
        openDialog(<ReportDialog file={file} />);
      },

      block(file: DriveFile) {
        openDialog(<BlockDialog file={file} />);
      },

      /** An item's link, as others open it; a shortcut's is its target's. */
      linkOf(file: DriveFile): string {
        const target = file.mimeType === SHORTCUT ? file.shortcutDetails : undefined;
        const { id, mimeType } = target ? { id: target.targetId, mimeType: target.targetMimeType ?? "" } : file;
        return linkTo(mimeType === FOLDER ? folderPath(id, about.rootFolderId) : pageOf({ id, mimeType }));
      },

      /** Copies the items' links, each on a line, with a way to who has access. */
      async copyLink(files: DriveFile[]) {
        await editorsAvailable();
        if (!(await copyText(files.map(actions.linkOf).join("\n")))) return;
        notify(files.length === 1 ? t("toast.linkCopied") : t("toast.linksCopied", { count: files.length }), [{ label: t("details.manageAccess"), run: () => actions.share(files) }]);
      },

      /** Opens an item: a folder's list, a shortcut's target, a file's preview. */
      open(file: DriveFile) {
        if (file.mimeType === FOLDER) return go(folderPath(file.id, about.rootFolderId));
        if (file.mimeType === SHORTCUT && file.shortcutDetails) {
          // One whose target is out of reach says so in its place; one in the trash is still shown.
          const broken = brokenOf(file);
          if (broken === "DELETED" || broken === "NO_ACCESS") return;
          if (file.shortcutDetails.targetMimeType === FOLDER) return go(folderPath(file.shortcutDetails.targetId, about.rootFolderId));
          return openPreview(file);
        }
        const { on, away } = offlineNow();
        if (on && away) return isHere(file.id) ? openPreview(file) : notify(t("offline.cannotOpen", { name: fileNameInLine(file.name) }));
        // A file of a kind an app the person uses by default opens (Settings ›
        // Manage apps) opens in it, where they may take its content out.
        const app = file.capabilities?.canDownload === false ? undefined : defaultAppFor(file, settings.defaultApps ?? []);
        if (app) return openInApp(app, file);
        // A file an editor edits opens in it, in a new tab; the editor counts
        // the view.
        if (opensInEditor(file)) return openEditor(file);
        // PDFs open in a new tab when the person's setting says so ('Open PDFs').
        if (file.mimeType === "application/pdf" && settings.openPdfs === "new-tab") return openPlace(`/drive/file/d/${file.id}/view`);
        openPreview(file);
      },

      /** Shows a file over the page whatever opens it: its preview (⌥⌘P). */
      preview(file: DriveFile, among?: DriveFile[]) {
        // Of several picked, the one picked last first and the others after it.
        if (among && among.length > 1) openPreview(among[among.length - 1], [...among].reverse());
        else if (file.mimeType !== FOLDER) openPreview(file);
      },

      label(files: DriveFile[], label?: Label) {
        openDialog(<ApplyLabels files={files} first={label} />);
      },

      /** Takes a shortcut's target back out of the trash; what the shortcut says of it is the server's to tell anew. */
      async restoreTarget(file: DriveFile) {
        if (!file.shortcutDetails) return;
        await keeping.restore([{ id: file.shortcutDetails.targetId, name: file.name } as DriveFile]);
        refresh();
      },

      /** Asks for access to a shortcut's target, at its address. */
      askForTarget(file: DriveFile) {
        if (file.shortcutDetails) openPlace(`/drive/file/d/${encodeURIComponent(file.shortcutDetails.targetId)}/view`);
      },

      /** Goes to the folder an item is in, the item picked there. */
      showLocation(file: DriveFile) {
        const parent = file.parents?.[0] ?? about.rootFolderId;
        pickWhenListed(file.id, parent, "center");
        go(folderPath(parent, about.rootFolderId));
      },

      async showTarget(file: DriveFile) {
        if (!file.shortcutDetails) return;
        try {
          const target = await api.get(file.shortcutDetails.targetId);
          const parent = target.parents?.[0];
          pickWhenListed(target.id, parent ?? "shared", "center");
          go(parent ? folderPath(parent, about.rootFolderId) : "/drive/shared-with-me");
        } catch (error) {
          fail(error);
        }
      },

      openInNewTab(file: DriveFile) {
        const id = file.mimeType === SHORTCUT && file.shortcutDetails ? file.shortcutDetails.targetId : file.id;
        window.open(file.mimeType === FOLDER ? folderPath(id, about.rootFolderId) : `/drive/file/d/${id}/view`, "_blank", "noopener");
      },

      async addToWorkspace(file: DriveFile, workspaceId: string, workspaceName: string) {
        try {
          await api.addToWorkspace(workspaceId, file.id);
          notify(t("toast.addedToWorkspace", { name: workspaceName }));
        } catch (error) {
          fail(error);
        }
      },

      newWorkspaceWith(file: DriveFile) {
        openDialog(
          <PromptDialog
            title={t("dialog.newWorkspace")}
            initial=""
            action={t("dialog.create")}
            onSubmit={async (name) => {
              const workspace = await api.createWorkspace(name);
              await api.addToWorkspace(workspace.id, file.id);
              notify(t("toast.addedToWorkspace", { name }));
              refresh();
            }}
          />,
        );
      },
    };
    const all = leavingToApps({ ...actions, ...making, ...keeping }, notify);
    return {
      ...all,
      /** What the buttons in an item's own row do. */
      inRow(action: RowAction, file: DriveFile) {
        if (action === "share") all.share(file);
        else if (action === "download") void all.download([file]);
        else if (action === "rename") all.rename(file);
        else if (action === "star") void all.star([file]);
        else if (action === "trash") all.trash([file]);
        else if (file.mimeType === SHORTCUT) all.askForTarget(file);
        else all.askAccess(file);
      },
    };
  }, [about.rootFolderId, notify, fail, openDialog, refresh, refreshAside, setFocused, keeping, making, keepUndo, settings.openPdfs, settings.defaultApps, settings.organization]);
}

export type Actions = ReturnType<typeof useActions>;
