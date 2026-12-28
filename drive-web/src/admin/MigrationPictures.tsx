// The pictures of the console's data import: files going into Leafen's drive,
// and a mark for each place they come from. They are drawn here, of plain
// shapes, and are no one's logo.
import type { ImportSource } from "../files/imports";
import { Icon } from "../icons";

const sheet = "M0 4a4 4 0 0 1 4-4h22l10 10v30a4 4 0 0 1-4 4H4a4 4 0 0 1-4-4z";
const folder = "M0 6a6 6 0 0 1 6-6h20l8 9h34a6 6 0 0 1 6 6v37a6 6 0 0 1-6 6H6a6 6 0 0 1-6-6z";

/** Files leaving a cloud for a folder, over the page's title. */
export function MovingPicture() {
  return (
    <svg className="ac-moving" viewBox="0 0 280 170" aria-hidden>
      <circle className="soft" cx="150" cy="86" r="82" />
      <path className="deep" d="M38 74a22 22 0 0 1 3-44 30 30 0 0 1 57-6 25 25 0 0 1 6 50z" />
      <g transform="translate(94 62) rotate(12)"><path className="paper" d={sheet} /><path className="line" d="M8 18h18M8 26h20M8 34h14" /></g>
      <path className="line strong" d="M144 74c14-16 34-16 46 4m1-13v14h-14" />
      <g transform="translate(168 88)"><path className="deep" d={folder} /><path className="front" d="M0 22h74v30a6 6 0 0 1-6 6H6a6 6 0 0 1-6-6z" /></g>
    </svg>
  );
}

/** What a group of the sources holds: folders of an office, a person's account, a box. */
export function GroupPicture({ of }: { of: "office" | "account" | "others" }) {
  return (
    <svg className="ac-moving small" viewBox="0 0 72 56" aria-hidden>
      {of === "office" && <><path className="deep" d="M6 8h28v40H6z" /><path className="front" d="M26 20h40v28H26z" /><path className="line" d="M12 16h8M12 24h8M12 32h8M34 30h24M34 38h16" /></>}
      {of === "account" && <><rect className="front" x="8" y="6" width="56" height="44" rx="6" /><circle className="deep" cx="28" cy="22" r="7" /><path className="deep" d="M15 42a13 13 0 0 1 26 0z" /><path className="line" d="M46 22h10M46 30h10" /></>}
      {of === "others" && <><path className="front" d="M8 20h56v30H8z" /><path className="deep" d="M14 6h44l6 14H8z" /><path className="line" d="M28 30h16" /></>}
    </svg>
  );
}

const marks = { googleDrive: "drive", oneDrive: "cloud", sharePoint: "workspaces", dropbox: "folder" } as const satisfies Record<ImportSource, string>;

/** A source's mark, on its line. */
export const SourceMark = ({ of }: { of: ImportSource }) => <span className="ac-source-mark"><Icon name={marks[of]} size={22} /></span>;
