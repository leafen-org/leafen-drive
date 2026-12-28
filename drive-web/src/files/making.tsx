// Making items of others: copies, by the menu or pasted, and shortcuts to
// them. However they are asked for they are told of alike — that they are
// being made, then what was, with an undo that takes away what was made and a
// redo that makes it again — and one made in the list shown is picked there.
import { asName } from "@leafen/shared-web/countedWords";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useMemo } from "react";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { FolderPicker } from "../dialogs/FolderPicker";
import { t } from "../i18n";
import { folderPath, go } from "../router";
import { useDrive } from "../state";
import { eachShown, showMade } from "./doing";
import { eachItem, notDone, told } from "./each";
import { notHere } from "./goesInto";
import { pickWhenListed } from "./picking";

/** How items are made of others, one of each, and what is said of it. */
type Making = {
  make: (file: DriveFile) => Promise<DriveFile>;
  doing: string;
  done: (made: DriveFile[]) => string;
  /** Made in a folder picked in a window, one alone is not gone to. */
  elsewhere?: boolean;
};

const copyName = (file: DriveFile) => asName(t("copy.name", { name: file.name }));
/** What a shortcut to an item leads to: a shortcut's is its own target. */
const targetOf = (file: DriveFile): DriveFile => (file.mimeType === SHORTCUT && file.shortcutDetails ? { ...file, id: file.shortcutDetails.targetId } : file);
const copying = (files: DriveFile[], name: (file: DriveFile) => string) =>
  files.length === 1 ? t("toast.copyingOne", { name: fileNameInLine(name(files[0])) }) : t("toast.copyingSome", { count: files.length });
/** A copy of an item: of a shortcut, another to the same item, which has no content to copy. */
const copyOf = (file: DriveFile, name: string, parent?: string) =>
  file.mimeType === SHORTCUT && parent ? api.createShortcut({ ...targetOf(file), name }, parent) : api.copy(file.id, name, parent);
/** Takes away one made, saying whether it was kept in the trash, as someone changed it since: a shortcut has nothing to keep. */
const unmake = (made: DriveFile) => (made.mimeType === SHORTCUT ? api.deleteForever(made.id).then(() => false) : api.unmake(made));

export function useMaking() {
  const { about, notify, fail, openDialog, refresh, refreshAside } = useDrive();
  return useMemo(() => {
    // One just made is picked in its folder's list, in place of what it was made from: asked for from another list
    // (`from`, its address), that folder is gone to, unless the person went elsewhere while it was made.
    const showOne = (made: DriveFile, from: string) => {
      const parent = made.parents?.[0];
      const place = parent && folderPath(parent, about.rootFolderId);
      const now = window.location.pathname;
      if (!place || (now !== place && now !== from)) return showMade([made]);
      pickWhenListed(made.id, parent);
      showMade([made]);
      if (now !== place) go(place);
    };
    const takeAway = async (made: DriveFile[]) => {
      let kept = 0;
      const { done, failed } = await eachShown(made, () => null, async (one) => void ((await unmake(one)) && kept++), { refused: refresh });
      refreshAside();
      if (failed.length) return done.length ? notify(notDone(failed)) : fail(failed[0].error);
      if (kept) notify(t("toast.copiesTrashed", { count: kept }));
    };
    /** Makes one of each item; refused for every one, it throws why the first was. */
    const makeOf = async (files: DriveFile[], how: Making) => {
      const from = window.location.pathname;
      notify(how.doing);
      const { done, failed } = await eachItem(files, how.make);
      if (!done.length) throw failed[0].error;
      const made = done.map(({ result }) => result);
      // Several made leave those picked as they are.
      if (files.length === 1 && !how.elsewhere) showOne(made[0], from);
      else showMade(made);
      notify(told(how.done(made), failed), [
        { label: t("toast.undo"), run: () => void takeAway(made), redo: () => void makeOf(files, how).catch(fail) },
      ]);
    };
    const shortcutsIn = (folder: DriveFile): Omit<Making, "elsewhere"> => {
      const to = folder.id === about.rootFolderId ? t("nav.myDrive") : folder.name;
      return {
        make: (target) => api.createShortcut(target, folder.id), doing: t("toast.shortcutAdding"),
        done: (made) => (made.length === 1 ? t("toast.shortcut", { to }) : t("toast.shortcuts", { to, count: made.length })),
      };
    };

    return {
      async copy(files: DriveFile[]) {
        await makeOf(files, {
          make: (file) => copyOf(file, copyName(file)), doing: copying(files, copyName),
          done: (made) => (made.length === 1 ? t("toast.copiedOne", { name: fileNameInLine(made[0].name) }) : t("toast.copiedSome", { count: made.length })),
        }).catch(fail);
      },

      /** Pastes copied items into a folder: copies, named as Make a copy names them where they lie beside what they are of. */
      async pasteCopies(files: DriveFile[], folder: DriveFile) {
        const plain = files.filter((file) => file.mimeType !== FOLDER);
        if (!plain.length) return;
        const name = (file: DriveFile) => (file.parents?.[0] === folder.id ? copyName(file) : file.name);
        await makeOf(plain, {
          make: (file) => copyOf(file, name(file), folder.id), doing: copying(plain, name),
          done: (made) => (made.length === 1 ? t("toast.copied", { name: fileNameInLine(made[0].name) }) : t("toast.copiedCount", { count: made.length })),
        }).catch(fail);
      },

      /** Pastes items as shortcuts in a folder (⇧⌘V). */
      async pasteShortcuts(files: DriveFile[], folder: DriveFile) {
        if (files.length) await makeOf(files.map(targetOf), shortcutsIn(folder)).catch(fail);
      },

      /** Shortcuts to the items, in the folder picked for them. */
      addShortcut(files: DriveFile[]) {
        openDialog(
          <FolderPicker
            title={files.length === 1 ? t("dialog.addShortcut", { name: fileNameInLine(files[0].name) }) : t("dialog.addShortcuts", { count: files.length })}
            action={t("dialog.addHere")}
            exclude={files.map((file) => file.id)}
            at={files.flatMap((file) => file.parents ?? [])}
            notHere={(folder) => notHere([], folder)}
            onPick={(folder) => makeOf(files.map(targetOf), { ...shortcutsIn(folder), elsewhere: true })}
          />,
        );
      },

      /** Another shortcut to the same item, beside it. */
      async copyShortcut(file: DriveFile) {
        const parent = file.parents?.[0];
        if (!file.shortcutDetails || !parent) return;
        await makeOf([file], {
          make: (one) => copyOf(one, copyName(one), parent), doing: t("toast.shortcutAdding"),
          done: (made) => t("toast.copied", { name: fileNameInLine(made[0].name) }),
        }).catch(fail);
      },
    };
  }, [about.rootFolderId, notify, fail, openDialog, refresh, refreshAside]);
}
