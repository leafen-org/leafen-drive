// Files dropped from the computer: a folder's screen, and Home into My Drive,
// take them, saying while they are dragged over where they will go — the folder
// row they are over, or the folder shown —, or why the person may put none
// there (noFiles.ts); the other lists take none. Nowhere
// on the drive does the browser open a file dropped where nothing takes it, in
// place of the drive.
import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon, KindIcon, type IconName } from "../icons";

/** Where the pointer last was with something dragged. */
let pointer = { x: 0, y: 0 };

/** Keeps the browser from opening a file dropped where nothing on the page takes it; once for the page. */
export function keepDropsOnPage(): void {
  const dragged = (event: DragEvent) => event.dataTransfer?.types.includes("Files") ?? false;
  window.addEventListener("dragover", (event) => (pointer = { x: event.clientX, y: event.clientY }), true);
  window.addEventListener("dragover", (event) => {
    if (!dragged(event) || event.defaultPrevented) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "none";
  });
  window.addEventListener("drop", (event) => dragged(event) && event.preventDefault());
}

/** Why nothing may be put here, said at the pointer and going with it, no farther than the window. */
function DropShut({ why }: { why: MessageKey }) {
  const card = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const go = () => {
      const { offsetWidth, offsetHeight, style } = card.current!;
      style.left = `${Math.min(pointer.x + 4, window.innerWidth - offsetWidth - 8)}px`;
      style.top = `${Math.min(pointer.y, window.innerHeight - offsetHeight - 8)}px`;
    };
    go();
    window.addEventListener("dragover", go, true);
    return () => window.removeEventListener("dragover", go, true);
  }, []);
  return <div className="drop-shut" ref={card} role="status"><Icon name="warning" size={20} />{t(why)}</div>;
}

/**
 * Where files dropped go, said under the list as they are dragged over it, in a pill with a cloud over it; the list is tinted
 * where they go into the folder it is of (`whole`), not into one of its rows. Where they may not be put it says why (`barred`).
 */
export function DropHint({ area, name, icon, whole = true, barred = null }: {
  area: RefObject<HTMLElement | null>; name: string; icon: IconName | "folder"; whole?: boolean; barred?: MessageKey | null;
}) {
  const [list, setList] = useState<{ left: number; top: number; width: number; height: number } | null>(null);
  useLayoutEffect(() => {
    const box = area.current?.querySelector(".view-scroll")?.getBoundingClientRect();
    if (!box) return;
    // The part of the list in view, wherever it is scrolled.
    setList({ left: box.left, top: box.top, width: box.width, height: Math.max(0, Math.min(box.bottom, window.innerHeight) - box.top) });
  }, [area]);
  if (!list) return null;
  return (
    <>
      {whole && <div className="drop-cover" style={list} aria-hidden><span /></div>}
      {barred ? (
        <DropShut why={barred} />
      ) : (
        <div className="drop-hint" style={{ bottom: window.innerHeight - list.top - list.height + 24 }} role="status">
          <span className="drop-hint-cloud">
            <svg width={72} height={50} viewBox="0 0 72 50" fill="currentColor" aria-hidden>
              <path d="M17 50A17 17 0 0 1 14 16.27A23 23 0 0 1 58.64 18.96A15.6 15.6 0 0 1 56.4 50Z" />
            </svg>
            <Icon name="upload" size={28} />
          </span>
          <span className="drop-hint-pill">
            {t("upload.dropTo")}
            <span className="drop-hint-place">{icon === "folder" ? <KindIcon kind="folder" size={16} /> : <Icon name={icon} size={16} />}<span>{name}</span></span>
          </span>
        </div>
      )}
    </>
  );
}
