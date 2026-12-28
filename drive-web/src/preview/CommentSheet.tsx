// The comments of a file in a narrow window, which has no room for them beside
// it: the file keeps the window's width, and they come up from its foot, one
// under another in the order of their parts, over its lower part.
import { useLayoutEffect, useRef } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Card, DraftCard, type CardsProps } from "./CommentCards";

/** How much of the document they cover, which it can be moved up by: none where what is under them is empty. */
function keepClear(sheet: HTMLElement): void {
  const doc = sheet.parentElement?.querySelector(".pv-doc"), ground = doc?.parentElement;
  if (!doc || !ground) return;
  const empty = ground.getBoundingClientRect().bottom - doc.getBoundingClientRect().bottom;
  sheet.parentElement?.style.setProperty("--under", `${Math.max(0, sheet.offsetHeight - empty)}px`);
}

export function CommentSheet({ onClose, ...props }: CardsProps & { onClose: () => void }) {
  const { comments, tops } = props;
  const inOrder = [...comments].sort((a, b) => (tops.get(a.id) ?? 0) - (tops.get(b.id) ?? 0));
  const sheet = useRef<HTMLElement>(null);
  // As they are drawn, before one of them is brought into sight; and as one grows by what is written in it.
  useLayoutEffect(() => void (sheet.current && keepClear(sheet.current)));
  useLayoutEffect(() => {
    const own = sheet.current, body = own?.parentElement, doc = body?.querySelector(".pv-doc");
    if (!own || !body || !doc) return;
    const watch = new ResizeObserver(() => keepClear(own));
    [own, doc].forEach((part) => watch.observe(part));
    return () => {
      watch.disconnect();
      body.style.removeProperty("--under");
    };
  }, []);
  return (
    <section className="pv-comment-sheet light-parts" aria-label={t("comment.comments")} ref={sheet}>
      <header className="pv-sheet-head">
        <h2>{t("comment.comments")}</h2>
        <button className="icon-button" aria-label={t("preview.close")} title={t("preview.close")} onClick={onClose}>
          <Icon name="close" size={20} />
        </button>
      </header>
      <div className="pv-sheet-list">
        <DraftCard key={props.fileId} {...props} />
        {inOrder.map((comment) => <Card key={comment.id} {...props} comment={comment} />)}
      </div>
    </section>
  );
}
