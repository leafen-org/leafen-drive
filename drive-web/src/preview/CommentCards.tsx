// The comments beside the document, each card level with the part it is
// about: a press opens it to reply, resolve, change or delete.
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Standing } from "@leafen/shared-web/commentStanding";
import { copyText } from "@leafen/shared-web/copyText";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { linkTo, type DriveUser } from "../api";
import { initials } from "../format";
import { language, t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { useDriveIfAny } from "../state";
import { CommentField } from "./CommentField";
import { withinWindow } from "./commentInSight";
import { regionsOfComment, timeOf } from "./comments";
import { clockOf } from "./MediaView";
import { previewApi, type DriveComment, type DriveReply } from "./previewApi";
import { NEW, type Held } from "./written";

/** A comment's time as its card writes it: the hour, then "today" or the day. */
export function commentTime(iso: string): string {
  const when = new Date(iso);
  const hour = when.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  if (when.toDateString() === new Date().toDateString()) return t("comment.today", { time: hour });
  return `${hour} ${when.toLocaleDateString(language(), when.getFullYear() === new Date().getFullYear() ? { month: "short", day: "numeric" } : { year: "numeric", month: "short", day: "numeric" })}`;
}

/** The comments' column beside what is previewed: a card and the space before it. */
export const SIDE = 306;
const GAP = 8;
/** The room at the window's end that the button to the next file takes: where a column stands in it, the button goes before the column. */
const STEP = 76;

/** Where the comment read or written stands: by how much off its part's top (part), how tall it is, whether its part is found yet, and the draft it was till sent. */
type Stood = { id: string; part: number; by: number; tall: number; found: boolean; draft?: Stood };

/**
 * How the cards' column stands in the window: how much room the document leaves past it, in the middle of a wide one, and
 * whether the button to the next file would be over its cards, the first of which starts at `first`.
 */
function roomOf(column: HTMLElement, foot: boolean, first: number): { past: number; atEnd: boolean } {
  const ground = column.closest(".pv-ground"), stage = column.closest<HTMLElement>(".pv-stage"), step = column.closest(".preview")?.querySelector(".pv-step.next");
  if (!ground || !stage) return { past: 0, atEnd: false };
  const laid = getComputedStyle(ground), past = Math.max(0, (parseFloat(laid.gridTemplateColumns.split(" ").at(-1) ?? "") || SIDE) - SIDE);
  // A film's few cards stand under the button, where they stay; a document's go by it as it scrolls.
  const under = foot && step && column.getBoundingClientRect().top + first > step.getBoundingClientRect().bottom;
  return { past, atEnd: !under && past + parseFloat(laid.paddingInlineEnd) + stage.offsetWidth - stage.clientWidth < STEP };
}

export type CardsProps = {
  fileId: string; /** A film's comments, which have no part to stand by. */ foot?: boolean;
  mayComment: boolean;
  comments: DriveComment[];
  /** How each comment stands to the version of the file shown, and the one being written. */
  standing: Map<string, Standing>;
  /** Where each comment's part starts, from the document's top; none of one whose part isn't found yet. */
  tops: Map<string, number>;
  active: string | null;
  onActive: (id: string | null) => void;
  /** The one being written: where its part starts, once found, and the film's moment it is at; `kept`, come back to with its file; and which it is of those begun, one taken to another part being another. */
  draft: { top?: number; time?: number; kept?: boolean; begun: number } | null;
  onDraft: (text: string, assignee: string | null) => Promise<boolean>;
  onDraftEnd: () => void;
  /** Where the words of a field are held, by what it is for: they come back with it. */
  held: (field: string) => Held;
  change: (work: () => Promise<unknown>) => Promise<boolean>;
  /** Asks whether those a comment names may open the file, and lets them where the person says so. */
  onReply: (comment: DriveComment, text: string, assignee: string | null) => Promise<boolean>;
};

/** They stand beside the document, each level with its part; a film's so that the last starts level with its player's row. */
export function CommentCards(props: CardsProps) {
  const { comments, tops, active, draft, foot = false } = props;
  const column = useRef<HTMLDivElement>(null);
  const [placed, setPlaced] = useState<Map<string, number>>(new Map());
  const [tall, setTall] = useState(0);
  const [past, setPast] = useState(0);
  const [atEnd, setAtEnd] = useState(false);
  // A film's column keeps to the room under it and scrolls on its own, the film staying put.
  const [room, setRoom] = useState<number | null>(null);
  const order = [...comments.map(({ id }) => ({ id, part: tops.get(id) })), ...(draft ? [{ id: "draft", part: draft.top }] : [])]
    .map(({ id, part }) => ({ id, top: part ?? 0, found: part !== undefined })).sort((a, b) => a.top - b.top);
  const key = JSON.stringify([order, active]);
  const stood = useRef<Stood>({ id: "", part: 0, by: 0, tall: 0, found: false });
  useLayoutEffect(() => {
    const place = () => {
      const cards = new Map([...(column.current?.querySelectorAll<HTMLElement>("[data-card]") ?? [])].map((card) => [card.dataset.card ?? "", card.offsetHeight]));
      const next = new Map<string, number>();
      // The one being read or written stands at its part; the others make room above and below it.
      const fixed = Math.max(0, order.findIndex((one) => one.id === (draft ? "draft" : active)));
      const by = foot || !order.length ? 0 : moved(order[fixed], draft !== null && !draft.kept);
      let bottom = -Infinity;
      for (let index = fixed; index < order.length; index++) {
        const top = Math.max(order[index].top + (index === fixed ? by : 0), bottom + GAP, 0);
        next.set(order[index].id, top);
        bottom = top + (cards.get(order[index].id) ?? 0);
      }
      let top = order.length ? (next.get(order[fixed].id) ?? 0) : 0;
      for (let index = fixed - 1; index >= 0; index--) {
        top = Math.min(order[index].top, top - GAP - (cards.get(order[index].id) ?? 0));
        next.set(order[index].id, top);
      }
      const row = foot && order.length ? column.current?.closest(".pv-ground")?.querySelector(".pv-film-row") : null;
      if (row && column.current) {
        // Moved down together, never above the column's top: a stack taller than the room starts at the top and runs on below.
        const by = Math.max(0, row.getBoundingClientRect().top - column.current.getBoundingClientRect().top - (next.get(order[order.length - 1].id) ?? 0));
        next.forEach((at, id) => next.set(id, at + by));
        bottom += by;
      }
      const stage = foot ? column.current?.closest(".pv-stage") : null;
      const free = stage && column.current ? Math.floor(stage.getBoundingClientRect().bottom - column.current.getBoundingClientRect().top - 16) : null;
      setRoom((was) => (was === free ? was : free));
      setPlaced((was) => (next.size === was.size && [...next].every(([id, at]) => was.get(id) === at) ? was : next));
      setTall(Math.max(0, bottom));
      if (column.current) {
        const { past, atEnd } = roomOf(column.current, foot, Math.min(...next.values()));
        setPast(past);
        setAtEnd(atEnd);
      }
    };
    /**
     * How far from its part the one being read or written stands: none, but a new one stands whole in the window, and is
     * there once sent too; as does one that grows while it is written in.
     */
    const moved = ({ id, top: part, found }: (typeof order)[number], begun: boolean): number => {
      const card = column.current?.querySelector<HTMLElement>(`[data-card="${CSS.escape(id)}"]`), was = stood.current;
      if (!card) return 0;
      const same = was.id === id, tall = card.offsetHeight;
      const now: Stood = same ? { ...was, part, tall, found } : { id, part, by: 0, tall, found, draft: was.id === "draft" ? was : undefined };
      const placed = found && !(same && was.found), sent = placed && now.draft !== undefined && Math.abs(now.draft.part - part) < 2;
      if (sent) now.by = now.draft?.by ?? 0;
      if (sent || (placed && begun) || (same && tall > was.tall && card.contains(document.activeElement))) now.by = withinWindow(card, Math.max(0, part + now.by)) - part;
      if (placed) now.draft = undefined;
      stood.current = now;
      return now.by;
    };
    place();
    const watch = new ResizeObserver(place);
    column.current?.querySelectorAll("[data-card]").forEach((card) => watch.observe(card));
    const ground = column.current?.closest(".pv-ground");
    if (ground) watch.observe(ground);
    // A film's size comes as it loads and goes with the window: the cards follow its row, and that of the film a newer version puts in its place.
    let film: Element | null = null;
    const follow = () => {
      const now = ground?.querySelector(".pv-film") ?? null;
      if (now === film) return;
      if (film) watch.unobserve(film);
      if ((film = now)) watch.observe(film);
    };
    const put = new MutationObserver(follow);
    if (foot && ground) (follow(), put.observe(ground, { childList: true, subtree: true }));
    return () => (watch.disconnect(), put.disconnect());
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return (
    <div className={`pv-comments light-parts${foot ? " foot" : ""}${draft || active ? " held" : ""}${atEnd ? " at-end" : ""}`} ref={column}
      style={{ ["--past" as string]: `${past}px`, ...(room === null ? { ["--tall" as string]: `${tall + 16}px` } : { height: room }) }}>
      {comments.map((comment) => (
        <Card key={comment.id} {...props} comment={comment} top={placed.get(comment.id) ?? tops.get(comment.id) ?? 0} />
      ))}
      <DraftCard key={props.fileId} {...props} top={placed.get("draft") ?? draft?.top ?? 0} />
    </div>
  );
}

/** The card a new comment is written in, while one is. */
export function DraftCard({ draft, standing, held, onDraft, onDraftEnd, top }: CardsProps & { top?: number }) {
  const about = useDriveIfAny()?.about;
  if (!draft || !about) return null;
  return (
    <article className="pv-comment open" data-card="draft" style={{ top }}>
      {draft.time !== undefined && <p className="pv-at">{clockOf(draft.time)}</p>}
      <Earlier words={standing.get("draft")?.earlier} />
      <Who user={about.user} />
      <CommentField key={draft.begun} focus={draft.kept ? false : "always"} held={held(NEW)} placeholder={t("comment.placeholder")} action={t("comment.comment")} onSend={onDraft} onCancel={onDraftEnd} />
    </article>
  );
}

/** Says that a comment is of an earlier version of the file, and what it was about there: that isn't in this one. */
function Earlier({ words, time }: { words: string | undefined; time?: number }) {
  if (words === undefined) return null;
  return (
    <div className="pv-earlier">
      <p>{t("comment.earlier")}{time !== undefined && ` · ${clockOf(time)}`}</p>
      {words && <blockquote data-own-words>{words}</blockquote>}
    </div>
  );
}

/** Who wrote it: a person's picture alone where no name is told, as to one who hasn't signed in. */
function Who({ user, time, children }: { user: DriveUser; time?: string; children?: ReactNode }) {
  const name = user.displayName || user.emailAddress;
  return (
    <header>
      <span className="avatar">{name ? initials(name) : <Icon name="person" size={20} filled />}</span>
      <span className="pv-who">
        {name && <b>{name}</b>}
        {time && <small>{commentTime(time)}</small>}
      </span>
      {children}
    </header>
  );
}

/** A comment's words, the people it names marked. */
function Words({ text }: { text: string }) {
  return (
    <p className="pv-words-said" data-own-words>
      {text.split(/((?:^|(?<=[\s(,;]))@[^\s@<>(),;]+@[^\s@<>(),;]+\.[^\s@<>(),;.!?:]+)/).map((part, index) => (index % 2 ? <mark key={index}>{part}</mark> : part))}
    </p>
  );
}

export function Card({ comment, standing, top, fileId, mayComment, change, onReply, active, onActive, held }: CardsProps & { comment: DriveComment; top?: number }) {
  const open = active === comment.id;
  const onOpen = () => onActive(comment.id);
  const notify = useDriveIfAny()?.notify;
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const said = comment.replies ?? [];
  // One being changed when its file was left is still being changed.
  const [editing, setEditing] = useState(() => [comment.id, ...said.map((reply) => reply.id)].find((id) => held(id).read()) ?? null);
  // A reply being written as the file is locked keeps its field, till it is let go: sent, it is refused with the reason and its words come back.
  const answer = held(`to ${comment.id}`);
  const [may, setMay] = useState(mayComment);
  const [kept, setKept] = useState(() => !mayComment && answer.read() !== undefined);
  if (may !== mayComment) (setMay(mayComment), setKept(!mayComment && answer.read() !== undefined));
  const { earlier } = standing.get(comment.id) ?? {}, time = timeOf(regionsOfComment(comment));
  const more = (event: React.MouseEvent, items: MenuItem[]) => {
    event.stopPropagation();
    const box = event.currentTarget.getBoundingClientRect();
    setMenu({ items, x: fromStart(sidesOf(box).start - 180), y: box.bottom });
  };
  const own = (id: string, mine: boolean, remove: () => Promise<unknown>): MenuItem[] =>
    mine && mayComment
      ? [
          { label: t("comment.edit"), icon: "edit", onSelect: () => setEditing(id) },
          { label: t("comment.delete"), icon: "trash", onSelect: () => void change(remove) },
        ]
      : [];
  const link: MenuItem = {
    label: t("comment.link"),
    icon: "link",
    onSelect: () => void copyText(linkTo(`/drive/file/d/${fileId}/view?disco=${encodeURIComponent(comment.id)}`)).then((copied) => copied && notify?.(t("toast.linkCopied"))),
  };
  return (
    <article
      className={`pv-comment${open ? " open" : ""}${comment.resolved ? " resolved" : ""}`}
      data-card={comment.id}
      style={{ top }}
      tabIndex={0}
      aria-label={comment.author.displayName ? t("comment.by", { who: comment.author.displayName }) : t("comment.comment")}
      onClick={() => !open && onOpen()}
      onKeyDown={(event) => {
        if (event.target !== event.currentTarget) return;
        if (event.key === "Enter" || event.key === " ") (event.preventDefault(), event.stopPropagation(), onOpen());
      }}
    >
      {time !== undefined && earlier === undefined && <p className="pv-at">{clockOf(time)}</p>}
      <Earlier words={earlier} time={time} />
      <Who user={comment.author} time={comment.createdTime}>
        {open && mayComment && (
          <button
            className="icon-button small"
            aria-label={t(comment.resolved ? "comment.reopen" : comment.assigneeEmailAddress ? "comment.markDone" : "comment.resolve")}
            title={t(comment.resolved ? "comment.reopen" : comment.assigneeEmailAddress ? "comment.markDone" : "comment.resolve")}
            onClick={(event) => {
              event.stopPropagation();
              void change(() => previewApi.reply(fileId, comment.id, { action: comment.resolved ? "reopen" : "resolve" }));
            }}
          >
            <Icon name={comment.resolved ? "reopen" : "check"} size={20} />
          </button>
        )}
        {open && (
          <button
            className="icon-button small" aria-label={t("comment.more")} aria-description={comment.author.displayName}
            onClick={(event) => more(event, [link, ...own(comment.id, comment.author.me, () => previewApi.deleteComment(fileId, comment.id).then(() => onActive(null)))])}
          >
            <Icon name="more" size={20} />
          </button>
        )}
      </Who>
      {comment.assigneeEmailAddress && <p className="pv-given">{t("comment.assigned", { who: comment.assigneeEmailAddress })}</p>}
      {editing === comment.id ? (
        <CommentField
          focus
          held={held(comment.id)}
          initial={comment.content}
          placeholder={t("comment.placeholder")}
          action={t("comment.save")}
          tasks={false}
          onSend={(text) => change(() => previewApi.updateComment(fileId, comment.id, text)).then((done) => (done && setEditing(null), done))}
          onCancel={() => setEditing(null)}
        />
      ) : (
        <Words text={comment.content} />
      )}
      {said.map((reply) => (
        <div key={reply.id} className="pv-reply">
          <Who user={reply.author} time={reply.createdTime}>
            {open && reply.author.me && mayComment && reply.content && (
              <button className="icon-button small" aria-label={t("comment.more")} aria-description={reply.author.displayName} onClick={(event) => more(event, own(reply.id, true, () => previewApi.deleteReply(fileId, comment.id, reply.id)))}>
                <Icon name="more" size={20} />
              </button>
            )}
          </Who>
          <ReplyWords reply={reply} />
          {editing === reply.id ? (
            <CommentField
              focus
              held={held(reply.id)}
              initial={reply.content}
              placeholder={t("comment.replyPlaceholder")}
              action={t("comment.save")}
              tasks={false}
              onSend={(text) => change(() => previewApi.updateReply(fileId, comment.id, reply.id, text)).then((done) => (done && setEditing(null), done))}
              onCancel={() => setEditing(null)}
            />
          ) : (
            reply.content && <Words text={reply.content} />
          )}
        </div>
      ))}
      {open && (mayComment || kept) && !editing && (
        <CommentField
          held={answer}
          placeholder={t(comment.resolved ? "comment.reopenPlaceholder" : "comment.replyPlaceholder")}
          action={t("comment.reply")}
          stays
          onSend={(text, assignee) => onReply(comment, text, assignee)}
          onCancel={() => setKept(false)}
        />
      )}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </article>
  );
}

function ReplyWords({ reply }: { reply: DriveReply }) {
  if (reply.action === "resolve") return <p className="pv-marked">{t("comment.markedResolved")}</p>;
  if (reply.action === "reopen") return <p className="pv-marked">{t("comment.markedReopened")}</p>;
  if (reply.assigneeEmailAddress) return <p className="pv-marked">{t("comment.assigned", { who: reply.assigneeEmailAddress })}</p>;
  return null;
}
