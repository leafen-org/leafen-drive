// A signature as it is shown: a name written in a hand, as large as its place
// takes it, or a drawing.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { SignatureWriting } from "../signaturesWire.generated";
import { signaturesApi, type Mark } from "./signatures";

/** Words on one line, as large as `share` of the place's height and no wider than the place. */
export function Words({ text, share = 0.62, size }: { text: string; share?: number; /** In pixels, where the words have a size of their own. */ size?: number }) {
  const box = useRef<HTMLSpanElement>(null);
  const [fit, setFit] = useState(0);
  useLayoutEffect(() => {
    const place = box.current?.parentElement;
    const words = box.current;
    if (!place || !words) return;
    const read = () => {
      const wanted = size ?? place.clientHeight * share;
      const shown = words.style.fontSize;
      words.style.fontSize = "100px";
      const wide = words.scrollWidth / 100;
      words.style.fontSize = shown;
      setFit(Math.min(wanted, (place.clientWidth * 0.96) / Math.max(wide, 0.01)));
    };
    read();
    const watch = new ResizeObserver(read);
    watch.observe(place);
    return () => watch.disconnect();
  }, [text, share, size]);
  return <span ref={box} className="signed-words" style={{ fontSize: fit || undefined }}>{text}</span>;
}

/** The names written so far, each asked for once. */
const written = new Map<string, Promise<SignatureWriting>>();
function writingOf(text: string): Promise<SignatureWriting> {
  let writing = written.get(text);
  if (!writing) {
    writing = signaturesApi.write(text);
    written.set(text, writing);
    writing.catch(() => written.delete(text));
  }
  return writing;
}

/** How long a name being typed rests before it is written anew; the one before it stands till then. */
const RESTS_MS = 150;

/** A name in the hand the signed PDF has it in; as its plain words where no hand has one of its letters, or none can be had. */
function Written({ text }: { text: string }) {
  const [shown, setShown] = useState<{ text: string; writing: SignatureWriting | null } | null>(null);
  const first = useRef(true);
  useEffect(() => {
    let live = true;
    const ask = () => void writingOf(text).then((writing) => live && setShown({ text, writing: writing.path ? writing : null }), () => live && setShown({ text, writing: null }));
    const wait = window.setTimeout(ask, first.current ? 0 : RESTS_MS);
    first.current = false;
    return () => {
      live = false;
      window.clearTimeout(wait);
    };
  }, [text]);
  if (!shown) return null;
  if (!shown.writing) return <Words text={text} />;
  const { path, top, width, height } = shown.writing;
  return (
    <svg className="signed-hand" viewBox={`0 ${top} ${width} ${height}`} preserveAspectRatio="xMidYMid meet" role="img" aria-label={shown.text}>
      <path d={path} />
    </svg>
  );
}

export function MarkShown({ mark }: { mark: Mark }) {
  if (!mark.strokes?.length) return mark.text ? <Written text={mark.text} /> : null;
  const height = 100;
  const width = height * (mark.aspect ?? 3);
  return (
    <svg className="signed-drawing" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="xMidYMid meet" aria-hidden>
      {mark.strokes.map((stroke, index) => (
        <path key={index} d={pathOf(stroke, width, height)} />
      ))}
    </svg>
  );
}

/** A pen's line through the middles between its spots, as the signed PDF draws it. */
export function pathOf(stroke: [number, number][], width: number, height: number): string {
  const spots = stroke.map(([x, y]) => [x * width, y * height]);
  if (!spots.length) return "";
  let path = `M${spots[0].map((each) => each.toFixed(1)).join(" ")}`;
  if (spots.length === 1) return `${path}l0.1 0`;
  for (let at = 1; at < spots.length; at++) {
    const [px, py] = spots[at - 1];
    const [x, y] = spots[at];
    const last = at === spots.length - 1;
    path += `Q${px.toFixed(1)} ${py.toFixed(1)} ${(last ? x : (px + x) / 2).toFixed(1)} ${(last ? y : (py + y) / 2).toFixed(1)}`;
  }
  return path;
}
