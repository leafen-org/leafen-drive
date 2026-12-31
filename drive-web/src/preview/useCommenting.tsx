// Commenting on what the preview shows: which comments stand beside it and
// where, the part picked for a new one — words, an area of a picture, or a
// film's moment — and sending one, once the people it names may open the file.
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import type { DriveFile } from "../api";
import { sharingApi } from "../share/sharingApi";
import { followPress } from "../shell/followPress";
import { useCommentsUnder, useDriveIfAny } from "../state";
import { boxesOf, commentBody, pagesOf, partUnder, regionsOf, type Box } from "@leafen/shared-web/commentParts";
import { useStanding } from "@leafen/shared-web/commentStanding";
import { useSettling } from "@leafen/shared-web/commentWords";
import { AccessForNamed } from "./CommentDialogs";
import { useCommentInSight } from "./commentInSight";
import { namedIn, timeOf, useComments, type CommentsShown, type Draft } from "./comments";
import type { Tools } from "./kinds";
import type { PdfDocument } from "./pdf";
import { filmTo, stopFilm, type Stamp } from "./MediaView";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";
import { previewApi, type DriveComment } from "./previewApi";
import { NEW, written } from "./written";

/** The least an area is drawn out: a press that moved less picks none, and a finger's that moved less was a tap. */
const LEAST = 6;
const LEAST_OF_FINGER = 16;
/** So large a square a finger's tap picks, about where it came down. */
const TAPPED = 44;
/** A failure no one is told of. */
const unsaid = () => undefined;
const topOf = (boxes: Box[] | undefined) => (boxes?.length ? Math.min(...boxes.map((box) => box.top)) : 0);

export function useCommenting({ id, file, doc, select, pages, pdf, drawn, zoom, room, off, timed = false }: {
  /** The file shown, which `file` is once it is read. */
  id: string;
  file: DriveFile | null;
  doc: RefObject<HTMLDivElement | null>;
  /** What of the document a comment is made on by picking it: none for a kind it is made on whole. */
  select: Tools["select"];
  pages: number;
  /** The PDF shown, whose pages say more than those drawn do. */
  pdf: PdfDocument | null;
  /** Changes as the document is drawn anew, so its parts are found again. */
  drawn: number;
  zoom: number;
  room: object;
  /** Nothing is shown to comment on. */
  off: boolean;
  /** A film: its comments are made at the moment it is at, or on the whole of it. */
  timed?: boolean;
}) {
  // Read with no sign-in, a file's comments are only read (link/LinkFile.tsx): no drive is round it to tell of a failure.
  const drive = useDriveIfAny();
  const fail = drive?.fail ?? unsaid;
  const { comments, change } = useComments(file?.id, fail);
  const [shown, setShown] = useState<CommentsShown>("open");
  // What was being written on it as its preview was closed is there again.
  const [again] = useState(() => written.opened(id));
  const [active, setOpen] = useState(again.active);
  const [picking, setPicking] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(again.draft && { ...again.draft, kept: true });
  // Whether what is round the draft's part is dark, and how many times one was begun, or taken to another part.
  const [dark, setDark] = useState(true);
  const [begun, setBegun] = useState(0);
  const [selected, setSelected] = useState<{ draft: Draft; top: number } | null>(null);
  const [area, setArea] = useState<Box | null>(null);
  // In a narrow window the comments come up from its foot (CommentSheet.tsx): asked for, and as one is opened or begun.
  const under = useCommentsUnder();
  const [up, setUp] = useState(again.draft !== null || again.active !== null);
  // The one to bring into sight, as this is drawn.
  const toBring = useRef<string | null>(again.draft ? "draft" : again.active);
  // Another file gone on to: what was being written stays with the one left, and what was with this one is back.
  const [at, setAt] = useState(id);
  if (at !== id) {
    written.leave(at, draft, active);
    const back = written.beside(id);
    setAt(id);
    setDraft(back.draft && { ...back.draft, kept: true });
    setOpen(back.active);
    toBring.current = back.draft ? "draft" : back.active;
    setUp(back.draft !== null || back.active !== null);
    setDark(true);
    setPicking(false);
    setSelected(null);
  }
  // What this device keeps of the file is there too as soon as it is read; the fields then begin with it, drawn anew.
  const [back, setBack] = useState(0);
  useEffect(() => {
    let here = true;
    void written.look(id).then((other) => {
      if (!here || !other) return;
      const its = written.opened(id);
      // One begun by hand meanwhile stands; one come back to is as it is kept, or gone where it was sent from another tab.
      setDraft((begun) => (begun && !begun.kept ? begun : its.draft && { ...its.draft, kept: true }));
      setOpen((read) => read ?? its.active);
      if (its.draft || its.active) (toBring.current = its.draft ? "draft" : its.active), setUp(true);
      setBack((times) => times + 1);
    });
    return () => void (here = false);
  }, [id]);
  useEffect(() => written.leave(id, draft, active), [id, draft, active]);
  const now = useRef(id);
  now.current = id;
  const leaving = useRef<() => void>(unsaid);
  leaving.current = () => written.close(id, draft, active);
  useEffect(() => () => leaving.current(), []);
  const newWords = written.heldIn(id, NEW);
  const allowed = file !== null && !off && !file.trashed && file.capabilities?.canComment !== false;
  const visible = useMemo(
    () => (shown === "hidden" || off ? [] : comments.filter((comment) => shown === "all" || !comment.resolved || comment.id === active)),
    [comments, shown, active, off],
  );
  const version = file?.headRevisionId;
  const standing = useStanding({ comments: visible, draft, version, doc, words: select === "text", pdf, drawn });
  const settling = useSettling(doc, [...standing.values()].some(({ regions }) => regions.some((region) => region.letters || region.text)));
  const [marks, setMarks] = useState<Map<string, Box[]>>(new Map());
  useLayoutEffect(() => {
    const box = doc.current;
    if (!box) return;
    const next = new Map<string, Box[]>();
    for (const [id, { regions, sought }] of standing) if (!sought) next.set(id, boxesOf(box, regions));
    setMarks((was) => (JSON.stringify([...was]) === JSON.stringify([...next]) ? was : next));
  }, [standing, drawn, settling, zoom, room]);
  // A film's cards have no part to stand by: they stand one under another, those at moments in the order of their moments, then those on the whole.
  const moments = useMemo(() => {
    const ranked = [...standing].map(([id, { regions }]) => ({ id, time: timeOf(regions) })).sort((a, b) => (a.time ?? Infinity) - (b.time ?? Infinity));
    const numbered = ranked.filter((one) => one.time !== undefined);
    return {
      rank: new Map(ranked.map((one, index) => [one.id, index])),
      stamps: numbered.map((one, index): Stamp => ({ id: one.id, time: one.time ?? 0, n: index + 1, on: one.id === active || one.id === "draft" })),
      at: new Map(ranked.map(({ id, time }) => [id, time])),
    };
  }, [standing, active]);
  const tops = useMemo(
    () => new Map(visible.flatMap(({ id }) => (timed || marks.has(id) ? [[id, timed ? (moments.rank.get(id) ?? 0) : topOf(marks.get(id))] as const] : []))),
    [visible, marks, timed, moments],
  );
  const partOf = (id: string): boolean | undefined => {
    const stands = standing.get(id);
    return stands && (stands.sought || stands.regions.some((region) => region.rect !== undefined || region.text !== undefined || region.letters !== undefined));
  };
  const bring = useCommentInSight(doc, partOf, [active, standing, marks, drawn, zoom, room]);
  if (toBring.current) (bring(toBring.current), (toBring.current = null));
  /** Opens a comment to read; one at a film's moment takes the film there. */
  const setActive = (id: string | null) => {
    setOpen(id);
    bring(id);
    if (id) setUp(true);
    const time = id === null ? undefined : moments.at.get(id);
    if (time !== undefined) filmTo(time);
  };
  /** The comment on what is under a press, the least of them where they lie one in another: a PDF's words stand over the marks, and take the press. */
  const markAt = ({ clientX, clientY }: { clientX: number; clientY: number }): string | null => {
    const origin = doc.current?.getBoundingClientRect();
    if (!origin) return null;
    return partUnder([...marks].filter(([key]) => key !== "draft"), clientX - origin.left, clientY - origin.top);
  };
  // Where a press in the document began: moved from there, it picks words or moves a picture, as one with Shift picks up to it.
  const pressed = useRef({ x: 0, y: 0, finger: false });
  /** A press in the document opens the comment on what it is on, but one on a link or a button there. */
  const onPress = (event: ReactMouseEvent) => {
    const { x, y, finger } = pressed.current;
    if (picking && select === "area" && finger) return onTapped(event);
    if (picking || event.shiftKey || Math.hypot(event.clientX - x, event.clientY - y) > 4) return;
    if ((event.target as Element).closest("a, button, input, select, textarea, video, .sign-field")) return;
    const key = markAt(event);
    if (key) setActive(key);
    else if (under && up) putAway();
  };
  /** Begins a comment on a part; one with words in it already takes them there. */
  const begin = (from: Draft) => {
    setDraft({ version, ...from });
    setBegun(begun + 1);
    setDark(true);
    setUp(true);
    setSelected(null);
    setActive(null);
    // What it is about stands over the comments that came up, not under them.
    if (under) toBring.current = "draft";
    setPicking(false);
    if (shown === "hidden") setShown("open");
    window.getSelection()?.removeAllRanges();
  };
  /** Lets go of a part being picked and of a comment begun with nothing written in it yet: words are never dropped by a press elsewhere. */
  const letGoUnwritten = () => {
    setPicking(false);
    if (newWords.read()) return;
    setDraft(null);
    setUp(false);
  };
  /** A press elsewhere lets go of the comment read, and puts the comments at the window's foot away: what is written there is there again as they come up. */
  const putAway = () => {
    setActive(null);
    setUp(false);
    letGoUnwritten();
  };
  /** The comment button: starts picking a part, or a comment where there is none to pick, another part for one with words in it; pressed again, lets go. */
  const start = () => {
    if (!allowed) return;
    if (draft && under && !up && !picking) return setUp(true);
    if (picking || (draft && !newWords.read())) return letGoUnwritten();
    if (selected) return begin(selected.draft);
    // A film takes one at the moment it stops at; another kind with no part to pick, one on the whole of it.
    if (timed) return begin({ regions: [{ time: stopFilm() }] });
    if (!select) return begin({ regions: [] });
    setPicking(true);
    setUp(false);
  };
  /** A film's comment button's other ways, behind its ▾: at the moment it is at, or on the whole file. */
  const kinds: MenuItem[] | undefined = timed && allowed
    ? [
        { label: t("comment.withTime"), onSelect: () => begin({ regions: [{ time: stopFilm() }] }) },
        { label: t("comment.onWholeFile"), onSelect: () => begin({ regions: [] }) },
      ]
    : undefined;
  const onSelected = () => {
    if (select !== "text" || !allowed) return;
    window.setTimeout(() => {
      const box = doc.current;
      const found = box && regionsOf(box, window.getSelection());
      if (!box || !found) return setSelected(null);
      if (picking) return begin({ regions: found.regions, words: found.words });
      const range = window.getSelection()!.getRangeAt(0).getBoundingClientRect();
      setSelected({ draft: { regions: found.regions, words: found.words, version }, top: range.top - box.getBoundingClientRect().top + range.height / 2 });
    });
  };
  /** The picture a press at `y` is on, or the one of several pages: which it is, and where it lies in the window. */
  const pictureAt = (y: number) => {
    const drawnPages = doc.current ? pagesOf(doc.current) : [];
    const picture = drawnPages.find((page) => y <= page.getBoundingClientRect().bottom) ?? drawnPages.at(-1);
    return picture && { page: Number(picture.dataset.page), within: picture.getBoundingClientRect() };
  };
  type Picture = NonNullable<ReturnType<typeof pictureAt>>;
  /** Begins a comment on a part of a picture, both as they lie in the window. */
  const beginOn = (part: Box, { page, within }: Picture) => {
    begin({ regions: [{ page, rect: { x: (part.left - within.left) / within.width, y: (part.top - within.top) / within.height, w: part.width / within.width, h: part.height / within.height } }] });
  };
  /** A finger's tap on a picture picks what lies about it. */
  const onTapped = ({ clientX, clientY }: { clientX: number; clientY: number }) => {
    const picture = pictureAt(clientY);
    if (!picture) return;
    const { within } = picture;
    const [width, height] = [Math.min(TAPPED, within.width), Math.min(TAPPED, within.height)];
    const from = (at: number, least: number, most: number) => Math.max(least, Math.min(most, at));
    beginOn({ left: from(clientX - width / 2, within.left, within.right - width), top: from(clientY - height / 2, within.top, within.bottom - height), width, height }, picture);
  };
  // Lets go of the area being drawn out. Picking ended meanwhile, by Escape or as another file is gone on to, ends that too.
  const drawing = useRef<() => void>(unsaid);
  useEffect(() => (picking ? () => drawing.current() : undefined), [picking]);
  /** Draws out the part of a picture a comment is about, or of the one of several pages it is begun on. */
  const onArea = (event: ReactPointerEvent) => {
    const finger = event.pointerType === "touch";
    if (event.isPrimary) pressed.current = { x: event.clientX, y: event.clientY, finger };
    const origin = doc.current?.getBoundingClientRect();
    const picture = pictureAt(event.clientY);
    if (!picking || select !== "area" || event.button !== 0 || !event.isPrimary || !origin || !picture) return;
    const { within } = picture;
    event.preventDefault();
    const hold = (x: number, y: number) => [Math.max(within.left, Math.min(within.right, x)), Math.max(within.top, Math.min(within.bottom, y))] as const;
    const from = hold(event.clientX, event.clientY);
    const rectTo = (move: { clientX: number; clientY: number }) => {
      const to = hold(move.clientX, move.clientY);
      return { left: Math.min(from[0], to[0]), top: Math.min(from[1], to[1]), width: Math.abs(to[0] - from[0]), height: Math.abs(to[1] - from[1]) };
    };
    drawing.current = followPress(
      event,
      (moved) => {
        const rect = rectTo(moved);
        setArea({ ...rect, left: rect.left - origin.left, top: rect.top - origin.top });
      },
      (at) => {
        setArea(null);
        const rect = at && rectTo(at);
        const least = finger ? LEAST_OF_FINGER : LEAST;
        if (rect && rect.width >= least && rect.height >= least) beginOn(rect, picture);
      },
    );
  };
  /** Lets the people a comment names who can't open the file yet open it, where the person says so. */
  const access = async (text: string): Promise<boolean> => {
    const named = namedIn(text);
    if (!file || !drive || !named.length || file.capabilities?.canShare === false) return true;
    const without = await sharingApi.withoutAccess(file.id, named);
    if (!without.length) return true;
    return new Promise((answer) => drive.openDialog(<AccessForNamed file={file} people={without} onAnswer={answer} />));
  };
  const send = async (work: () => Promise<unknown>, text: string) => {
    try {
      if (!(await access(text))) return false;
    } catch (error) {
      fail(error);
      return false;
    }
    return change(work);
  };
  const onDraft = async (text: string, assignee: string | null) => {
    if (!file || !draft) return false;
    let made: DriveComment | undefined;
    const done = await send(async () => {
      made = await previewApi.createComment(file.id, { ...commentBody(draft, text, pages), ...(assignee ? { assigneeEmailAddress: assignee } : {}) });
    }, text);
    // Its card takes the place of the one it was written in once it is read: nothing beside the document goes away till then, nor moves it.
    if (!made) return done;
    if (now.current !== file.id) written.leave(file.id, null, made.id);
    else {
      setDraft(null);
      setActive(made.id);
    }
    return done;
  };
  const onReply = (on: DriveComment, text: string, assignee: string | null) =>
    send(() => previewApi.reply(file?.id ?? "", on.id, { content: text, ...(assignee ? { assigneeEmailAddress: assignee } : {}) }), text);
  const endDraft = () => {
    newWords.hold(null);
    setDraft(null);
    setUp(false);
  };
  /** Escape lets go of what is being picked, and of a comment with nothing written in it. One with words stays: the dark round its part goes, and the next Escape is the preview's. Says whether it did any of it. */
  const escaped = (): boolean => {
    if (draft && newWords.read()) {
      const shaded = dark && select === "area" && draft.regions.length > 0;
      if (picking) setPicking(false);
      else if (shaded) setDark(false);
      return picking || shaded;
    }
    if (!picking && !draft && !selected) return false;
    setPicking(false);
    endDraft();
    setSelected(null);
    return true;
  };
  const any = visible.length > 0 || draft !== null;
  // With none left they are put away: one another person writes later doesn't come up by itself.
  if (up && !any && active === null) setUp(false);
  const draftTop = timed ? (moments.rank.get("draft") ?? 0) : marks.has("draft") ? topOf(marks.get("draft")) : undefined;
  return {
    allowed, shown, setShown, active, setActive, picking, setPicking, draft, endDraft, selected, begin, start, escaped, letGoUnwritten,
    visible, standing, marks, tops, area, draftTop,
    /** They stand beside the document; in a narrow window they are at its foot, `up` or put away. */
    beside: any && !under, up: any && under && up, putAway,
    under: any && under ? { count: visible.length, up, onPress: () => (up ? putAway() : setUp(true)) } : null,
    markAt, onPress, onSelected, onArea, onDraft, onReply, change, timed, kinds, stamps: moments.stamps,
    draftCard: draft && file?.id === id ? { top: draftTop, time: moments.at.get("draft"), kept: draft.kept, begun } : null,
    /** The part marked as the one read or written on. */
    lit: draft && dark && !picking ? "draft" : active,
    held: (field: string) => written.heldIn(id, field),
    /** Changes as what was written there comes back while they stand: the cards are drawn anew by it. */
    back,
  };
}

export type Commenting = ReturnType<typeof useCommenting>;
