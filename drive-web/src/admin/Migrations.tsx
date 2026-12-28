// The admin console's data import: where from — each source opens its page of
// steps (MigrationSteps) —, the organization's imports so far, each with its
// status report (MigrationPage), and how an import goes.
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { readShownText } from "@leafen/shared-web/readText";
import type { ImportSource } from "../files/imports";
import { formatSize, formatTime } from "../format";
import { formatNumber, t, type MessageKey } from "../i18n";
import { go } from "../router";
import { GroupPicture, MovingPicture, SourceMark } from "./MigrationPictures";
import { migrationsApi, type Migration, type MigrationState, type Pair, type RefusedLine } from "./migrationsApi";
import { addressOf, Crumbs } from "./parts";
import { Icon } from "../icons";
import { failed, type ScreenProps } from "./useAdmin";

export const sourceNames: Record<ImportSource, string> = { googleDrive: "Google Drive", dropbox: "Dropbox", oneDrive: "OneDrive", sharePoint: "SharePoint" };
export const stateWords: Record<MigrationState, MessageKey> = {
  notStarted: "migration.state.notStarted", running: "migration.state.running", partly: "migration.state.partly", done: "migration.state.done",
};
const refusals: Record<string, MessageKey> = {
  noSource: "migration.line.noSource", noTarget: "migration.line.noTarget", targetNotFound: "migration.line.targetNotFound",
  manyDrives: "migration.line.manyDrives", notMember: "migration.line.notMember", notOurs: "migration.line.notOurs",
};
export const counted = (value: number) => formatNumber(value);
const sourceAbout: Record<ImportSource, MessageKey> = {
  googleDrive: "migration.sourceAbout.googleDrive", dropbox: "migration.sourceAbout.dropbox", oneDrive: "migration.sourceAbout.oneDrive", sharePoint: "migration.sourceAbout.sharePoint",
};
/** The sources, grouped by what they hold. */
const fromWhere: { title: MessageKey; picture: "office" | "account" | "others"; sources: ImportSource[] }[] = [
  { title: "migration.from.microsoft", picture: "office", sources: ["oneDrive", "sharePoint"] },
  { title: "migration.from.google", picture: "account", sources: ["googleDrive"] },
  { title: "migration.from.others", picture: "others", sources: ["dropbox"] },
];
/** How an import goes, a card each. */
const how: [title: MessageKey, body: MessageKey][] = [
  ["migration.how.export", "migration.how.exportBody"], ["migration.how.pair", "migration.how.pairBody"],
  ["migration.how.send", "migration.how.sendBody"], ["migration.how.again", "migration.how.againBody"],
];

/** A source, its line opened and closed over what it brings and the press that begins. */
function Source({ source }: { source: ImportSource }) {
  const [open, setOpen] = useState(true);
  const body = useId();
  return (
    <div className="ac-source">
      <button className="ac-source-line" aria-expanded={open} aria-controls={body} onClick={() => setOpen(!open)}>
        <SourceMark of={source} /><span className="grow">{sourceNames[source]}</span><Icon name={open ? "up" : "down"} size={20} />
      </button>
      <div id={body} className="ac-source-body" hidden={!open}>
        <p>{t(sourceAbout[source])}</p>
        <button className="pill-button primary" aria-label={`${t("migration.importButton")}: ${sourceNames[source]}`} onClick={() => go(addressOf(`data/migration/new/${source}`))}>{t("migration.importButton")}</button>
      </div>
    </div>
  );
}

export function Migrations({ notify }: ScreenProps) {
  const [list, setList] = useState<Migration[] | null>(null);
  const load = useCallback(() => void migrationsApi.list().then(setList, failed(notify)), [notify]);
  useEffect(load, [load]);
  // How far the going ones are.
  const going = list?.some((one) => one.state === "running");
  useEffect(() => {
    if (!going) return;
    const turn = window.setInterval(load, 3000);
    return () => window.clearInterval(turn);
  }, [going, load]);
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.data") }, { name: t("admin.nav.importExport") }, { name: t("migration.title") }]} />
      <div className="ac-page ac-import">
        <header className="ac-import-head">
          <div>
            <h2>{t("migration.headline")}</h2>
            <p>{t("migration.about")}</p>
            <dl>
              <div><dt>{t("migration.cost")}</dt><dd>{counted(0)}</dd></div>
              <div><dt>{t("migration.stepCount")}</dt><dd>{counted(4)}</dd></div>
            </dl>
          </div>
          <MovingPicture />
        </header>
        {fromWhere.map(({ title, picture, sources }) => (
          <section key={title} className="ac-sources">
            <header><GroupPicture of={picture} /><h3>{t(title)}</h3></header>
            {sources.map((source) => <Source key={source} source={source} />)}
          </section>
        ))}
        <section className="ac-box ac-list">
          <header className="ac-list-head"><h3>{t("migration.past")}</h3></header>
          <table className="ac-table">
            <thead><tr><th>{t("migration.name")}</th><th>{t("migration.source")}</th><th>{t("migration.state")}</th><th className="number">{t("migration.lines")}</th>
              <th className="number">{t("migration.files")}</th><th className="number">{t("migration.leftOut")}</th><th>{t("migration.made")}</th></tr></thead>
            <tbody>
              {list?.length === 0 && <tr><td colSpan={7} className="muted">{t("migration.none")}</td></tr>}
              {list?.map((one) => (
                <tr key={one.id} className="ac-opens" onClick={() => go(addressOf(`data/migration/${one.id}`))}>
                  <td><button className="ac-link">{one.name}</button></td>
                  <td>{sourceNames[one.source]}</td>
                  <td>{t(stateWords[one.state])}</td>
                  <td className="number">{t("migration.linesDone", { done: counted(one.lineCount.done), all: counted(one.lineCount.all) })}</td>
                  <td className="number">{counted(one.filesDone)} · {formatSize(one.bytes)}</td>
                  <td className="number">{counted(one.failed)}</td>
                  <td>{formatTime(one.createdTime)}<div className="muted small">{one.createdBy}</div></td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
        <section className="ac-how">
          <h3>{t("migration.how")}</h3>
          <ol>
            {how.map(([title, body]) => <li key={title}><h4>{t(title)}</h4><p>{t(body)}</p></li>)}
          </ol>
        </section>
      </div>
    </>
  );
}

/** A table of two columns, typed, pasted from a spreadsheet, or read from a CSV file; with an example of its file's form. */
export function PairTable({ label, body, value, onChange, sample, example }: {
  label: string; body: string; value: string; onChange: (text: string) => void; sample?: () => void; example?: string[][];
}) {
  const [showing, setShowing] = useState(false);
  return (
    <div className="ac-pairs">
      {example && <button type="button" className="ac-link" aria-expanded={showing} onClick={() => setShowing(!showing)}>{t("migration.example")}</button>}
      {example && showing && (
        <div className="ac-example" role="status">
          <span>{t("migration.exampleBody")}</span>
          <table className="ac-table"><tbody>
            <tr><th />{example[0].map((_, at) => <th key={at}>{String.fromCharCode(65 + at)}</th>)}</tr>
            {example.map((row, at) => <tr key={at}><th>{at + 1}</th>{row.map((cell, column) => <td key={column}>{cell}</td>)}</tr>)}
          </tbody></table>
        </div>
      )}
      <label>{label}<textarea rows={8} spellCheck={false} value={value} placeholder={"kim@old.example, kim@company.example"} onChange={(event) => onChange(event.target.value)} /></label>
      <span className="ac-choice-body">{body}</span>
      <span className="ac-pairs-acts">
        <label className="pill-button primary">{t("migration.pickCsv")}
          <input type="file" accept=".csv,.tsv,.txt,text/csv" hidden onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (file) void file.arrayBuffer().then((bytes) => onChange(readShownText(new Uint8Array(bytes)).text));
          }} />
        </label>
        {sample && <button type="button" className="text-button" onClick={sample}><Icon name="download" size={18} />{t("migration.sample")}</button>}
      </span>
    </div>
  );
}

/** The lines of a table that can't be taken, each with why. */
export function RefusedLines({ lines }: { lines: RefusedLine[] }) {
  // The start that was refused is steps below, where nothing would seem to have come of it.
  const said = useRef<HTMLDivElement>(null);
  useEffect(() => void said.current?.scrollIntoView({ block: "center" }), [lines]);
  if (!lines.length) return null;
  return (
    <div ref={said} className="ac-refused" role="alert">
      <strong>{t("migration.refused", { count: lines.length })}</strong>
      <ul>
        {lines.slice(0, 50).map((line) => (
          <li key={line.line}>{t("migration.refusedLine", { line: counted(line.line), source: line.source, target: line.target })} — {t(refusals[line.reason] ?? "migration.line.targetNotFound")}</li>
        ))}
      </ul>
    </div>
  );
}

/** Pairs as the table writes them. */
export const tableOf = (pairs: Pair[]): string => pairs.map(({ source, target }) => `${source}, ${target}`).join("\n");
