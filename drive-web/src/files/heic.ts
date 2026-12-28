// A photo as iPhones keep theirs (HEIC), for a browser that shows none: its
// container is read here, and its tiles are decoded by the browser's own HEVC
// decoder (WebCodecs), which is the computer's. Nothing that decodes HEVC
// comes with the drive, and a browser without a decoder has no picture.

/** The types a phone's photo comes under. */
export const isHeic = (mimeType: string) => /^image\/hei[cf]$/.test(mimeType.split(";")[0].toLowerCase());

/** More pixels than any phone's photo has aren't drawn, nor more tiles. */
const PIXELS_MOST = 120_000_000;
const TILES_MOST = 1024;

type Box = { type: string; from: number; to: number };
type Kept = { inMeta: boolean; parts: [from: number, length: number][] };
/** What is read of the file's list of what it holds: the picture's own number, each item's type, place, properties and tiles. */
type Held = { shown: number; types: Map<number, string>; kept: Map<number, Kept>; has: Map<number, Box[]>; tiles: Map<number, number[]>; within: Box | null };

/** Reads numbers one after another; past the end it throws, as the file is cut short or isn't what it says. */
class Reader {
  constructor(readonly view: DataView, public at: number) {}
  number(bytes: number): number {
    let value = 0;
    for (let read = 0; read < bytes; read++) value = value * 256 + this.view.getUint8(this.at++);
    return value;
  }
  letters(): string {
    return String.fromCharCode(this.number(1), this.number(1), this.number(1), this.number(1));
  }
}

function boxes(view: DataView, from: number, to: number): Box[] {
  const found: Box[] = [];
  while (from + 8 <= to) {
    const reader = new Reader(view, from);
    let size = reader.number(4);
    const type = reader.letters();
    if (size === 1) size = reader.number(8);
    const end = size === 0 ? to : from + size;
    if (end < reader.at || end > to) throw new Error("a box past its end");
    found.push({ type, from: reader.at, to: end });
    from = end;
  }
  return found;
}

function heldIn(view: DataView): Held {
  const meta = boxes(view, 0, view.byteLength).find(({ type }) => type === "meta");
  if (!meta) throw new Error("no pictures in it");
  const held: Held = { shown: 0, types: new Map(), kept: new Map(), has: new Map(), tiles: new Map(), within: null };
  for (const box of boxes(view, meta.from + 4, meta.to)) {
    const reader = new Reader(view, box.from);
    if (box.type === "idat") held.within = box;
    if (box.type === "iprp") readProperties(view, box, held);
    if (!["pitm", "iinf", "iloc", "iref"].includes(box.type)) continue;
    const version = reader.number(1);
    reader.number(3);
    if (box.type === "pitm") held.shown = reader.number(version ? 4 : 2);
    if (box.type === "iinf") {
      for (const item of boxes(view, reader.at + (version ? 4 : 2), box.to)) {
        const inside = new Reader(view, item.from), kind = inside.number(1);
        inside.number(3);
        if (item.type !== "infe" || kind < 2) continue;
        const id = inside.number(kind === 2 ? 2 : 4);
        inside.number(2);
        held.types.set(id, inside.letters());
      }
    }
    if (box.type === "iloc") readPlaces(reader, version, held);
    if (box.type === "iref") {
      for (const link of boxes(view, reader.at, box.to)) {
        const inside = new Reader(view, link.from), wide = version ? 4 : 2;
        const of = inside.number(wide), count = inside.number(2);
        if (link.type === "dimg") held.tiles.set(of, Array.from({ length: count }, () => inside.number(wide)));
      }
    }
  }
  return held;
}

/** Where each item's bytes are: in the file, or beside the list itself. */
function readPlaces(reader: Reader, version: number, held: Held): void {
  const [sizes, more] = [reader.number(1), reader.number(1)];
  const wide = version < 2 ? 2 : 4;
  for (let left = reader.number(wide); left > 0; left--) {
    const id = reader.number(wide), way = version ? reader.number(2) & 15 : 0;
    reader.number(2);
    const base = reader.number(more >> 4), parts: Kept["parts"] = [];
    for (let part = reader.number(2); part > 0; part--) {
      if (version) reader.number(more & 15);
      const from = base + reader.number(sizes >> 4);
      parts.push([from, reader.number(sizes & 15)]);
    }
    if (way < 2) held.kept.set(id, { inMeta: way === 1, parts });
  }
}

/** The properties the items share, and which are each one's, in their order. */
function readProperties(view: DataView, within: Box, held: Held): void {
  const inside = boxes(view, within.from, within.to), all = inside.find(({ type }) => type === "ipco");
  const shared = all ? boxes(view, all.from, all.to) : [];
  for (const box of inside.filter(({ type }) => type === "ipma")) {
    const reader = new Reader(view, box.from), version = reader.number(1), wide = reader.number(3) & 1;
    for (let left = reader.number(4); left > 0; left--) {
      const id = reader.number(version ? 4 : 2);
      const numbers = Array.from({ length: reader.number(1) }, () => reader.number(wide ? 2 : 1) & (wide ? 0x7fff : 0x7f));
      held.has.set(id, numbers.flatMap((number) => shared[number - 1] ?? []));
    }
  }
}

function bytesOf(view: DataView, held: Held, id: number): Uint8Array<ArrayBuffer> {
  const kept = held.kept.get(id);
  if (!kept) throw new Error("an item with no place");
  const start = kept.inMeta ? held.within?.from ?? 0 : 0;
  const parts = kept.parts.map(([from, length]) => new Uint8Array(view.buffer as ArrayBuffer, view.byteOffset + start + from, length));
  const whole = new Uint8Array(parts.reduce((sum, part) => sum + part.length, 0));
  let at = 0;
  for (const part of parts) {
    whole.set(part, at);
    at += part.length;
  }
  return whole;
}

const contentOf = (view: DataView, box: Box) => new Uint8Array(view.buffer as ArrayBuffer, view.byteOffset + box.from, box.to - box.from);

/**
 * What a decoder is asked for, as the photo's own settings (hvcC) say: ISO/IEC 14496-15's name for them. A phone's photo is
 * of the profile for still pictures, which a decoder of films may not name though it reads one: where the photo says it is
 * read as the main profile too, that is asked for next.
 */
function codecsOf(settings: Uint8Array): string[] {
  const [, first, ...rest] = settings;
  const kept = rest.slice(0, 4).reduce((sum, byte) => sum * 256 + byte, 0);
  const turned = parseInt([...kept.toString(2).padStart(32, "0")].reverse().join(""), 2);
  const held = rest.slice(4, 10);
  while (held.length && !held[held.length - 1]) held.pop();
  const limits = [`${first & 32 ? "H" : "L"}${rest[10]}`, ...held.map((byte) => byte.toString(16))];
  const own = ["hvc1", `${["", "A", "B", "C"][first >> 6]}${first & 31}`, turned.toString(16), ...limits].join(".");
  return (first & 31) === 3 && turned & 2 ? [own, ["hvc1.1.6", ...limits].join(".")] : [own];
}

/** The colours a phone's photo is in, where it says so by a profile and not by numbers: Display P3's. */
const P3: VideoColorSpaceInit = { primaries: "smpte432" as VideoColorPrimaries, transfer: "iec61966-2-1", matrix: "smpte170m", fullRange: true };
const inP3 = (profile: Uint8Array) => /D.?i.?s.?p.?l.?a.?y.? .?P.?3/.test(String.fromCharCode(...profile.subarray(0, 1024)));

let asked: Promise<boolean> | null = null;
/** Whether the browser has a decoder for a phone's photos, asked once a page. A page not reached by HTTPS has none. */
export const decodesHeic = (): Promise<boolean> => (asked ??= typeof VideoDecoder === "undefined" ? Promise.resolve(false)
  : VideoDecoder.isConfigSupported({ codec: "hvc1.1.6.L93.B0", codedWidth: 512, codedHeight: 512 }).then(({ supported }) => supported === true, () => false));

/** Draws a photo, no longer than `most` on a side and turned as its camera says; null where it isn't one, or the browser has no decoder. */
export async function drawHeic(bytes: Uint8Array, most: number): Promise<HTMLCanvasElement | null> {
  if (typeof VideoDecoder === "undefined") return null;
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength), held = heldIn(view);
  const property = (id: number, type: string) => held.has.get(id)?.find((box) => box.type === type);
  const kind = held.types.get(held.shown);
  const tiles = kind === "grid" ? held.tiles.get(held.shown) ?? [] : kind === "hvc1" ? [held.shown] : [];
  const settings = tiles.length ? property(tiles[0], "hvcC") : undefined, tile = tiles.length ? property(tiles[0], "ispe") : undefined;
  if (!settings || !tile || tiles.length > TILES_MOST) return null;
  const size = new Reader(view, tile.from + 4), across = size.number(4), down = size.number(4);
  let [width, height, columns] = [across, down, 1];
  if (kind === "grid") {
    const grid = bytesOf(view, held, held.shown), reader = new Reader(new DataView(grid.buffer), 1), wide = reader.number(1) & 1 ? 4 : 2;
    const rows = reader.number(1) + 1;
    columns = reader.number(1) + 1;
    [width, height] = [reader.number(wide), reader.number(wide)];
    if (rows * columns !== tiles.length) return null;
  }
  if (!width || !height || width * height > PIXELS_MOST) return null;
  const colours = property(held.shown, "colr") ?? property(tiles[0], "colr");
  const profile = colours && String.fromCharCode(...contentOf(view, colours).subarray(0, 4)) !== "nclx" && inP3(contentOf(view, colours));
  const asking = { description: contentOf(view, settings), codedWidth: across, codedHeight: down, ...(profile ? { colorSpace: P3 } : {}) };
  let config: VideoDecoderConfig | undefined;
  for (const codec of codecsOf(contentOf(view, settings))) {
    if (!config && (await VideoDecoder.isConfigSupported({ codec, ...asking })).supported) config = { codec, ...asking };
  }
  if (!config) return null;
  const scale = Math.min(1, most / Math.max(width, height));
  const drawn = document.createElement("canvas");
  [drawn.width, drawn.height] = [Math.max(1, Math.round(width * scale)), Math.max(1, Math.round(height * scale))];
  const context = drawn.getContext("2d")!;
  let count = 0;
  await new Promise<void>((done, failed) => {
    const decoder = new VideoDecoder({
      output: (frame) => {
        // Each tile's edges are where the next one's are, at any scale.
        const column = frame.timestamp % columns, row = Math.floor(frame.timestamp / columns);
        const [left, top] = [Math.round(column * across * scale), Math.round(row * down * scale)];
        context.drawImage(frame, left, top, Math.round((column + 1) * across * scale) - left, Math.round((row + 1) * down * scale) - top);
        frame.close();
        count += 1;
      },
      error: failed,
    });
    decoder.configure(config!);
    tiles.forEach((id, index) => decoder.decode(new EncodedVideoChunk({ type: "key", timestamp: index, data: bytesOf(view, held, id) })));
    decoder.flush().then(() => (decoder.close(), done()), failed);
  });
  return count === tiles.length ? turned(drawn, (held.has.get(held.shown) ?? []).map((box) => [box.type, view.getUint8(box.from)])) : null;
}

/** The picture as it is seen: its turns to the left by quarters (irot) and its flips (imir), in their order. */
function turned(picture: HTMLCanvasElement, ways: [type: string, value: number][]): HTMLCanvasElement {
  for (const [type, value] of ways) {
    const quarters = type === "irot" ? value & 3 : 0;
    if (!quarters && type !== "imir") continue;
    const next = document.createElement("canvas"), onSide = quarters % 2 === 1;
    [next.width, next.height] = onSide ? [picture.height, picture.width] : [picture.width, picture.height];
    const context = next.getContext("2d")!;
    context.translate(next.width / 2, next.height / 2);
    if (type === "imir") context.scale(value & 1 ? -1 : 1, value & 1 ? 1 : -1);
    context.rotate((-quarters * Math.PI) / 2);
    context.drawImage(picture, -picture.width / 2, -picture.height / 2);
    picture = next;
  }
  return picture;
}
