// A page of the console that reads a log: which log, the last seven days at
// first, narrowed by its filters, a page at a time, each event opening beside
// the list, and taken out as a CSV file. Nothing here changes a log.
import { useEffect, useState, type ReactNode } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { Pick } from "../OnePick";
import { useKeyboardBack } from "../shell/keyboardPlace";
import { downloadCsv } from "./csv";
import type { LogConditions as Written } from "../logWire.generated";
import { dates, Filters, span, type Filter, type Filtered } from "./Filters";
import { fromFilters, LogConditions, written, type Group } from "./LogConditions";
import { Crumbs, PageFoot } from "./parts";
import { day } from "./RestoreDialog";
import { failed, usePages, type ScreenProps } from "./useAdmin";

/** An event as a log's page shows it: its cells, and all that is kept of it. */
export type LogLine = { id: string; cells: string[]; facts: [name: string, value: string][] };
/** A column of a log: one that opens the event, one with whoever did it, and, of a log whose columns are chosen, one that always shows or that begins hidden. */
export type LogHead = { label: MessageKey; kind?: "opens" | "actor"; fixed?: boolean; off?: boolean };
/** What a log is asked: the days by the person's own clock, whose, and where a page goes on from; or, of a log asked by conditions, those as the server takes them. */
export type LogAsked = { startTime: string; endTime: string; userKey: string; conditions: string; pageToken: string; most: number };
/** The two ways a log is asked: by filters, all of them met, or by conditions put together. */
const ways = { filters: "admin.log.byFilters", conditions: "admin.log.byConditions" } satisfies Record<string, MessageKey>;
type Way = keyof typeof ways;

/** The logs there are, each a page of its own. */
const logs: [path: string, title: MessageKey][] = [["reporting/audit/admin", "admin.log.title"], ["reporting/audit/drive", "admin.driveLog.title"], ["reporting/audit/rules", "dlp.log.title"]];

/** A moment as the log writes it: the clock's own time and how far it is from UTC. */
export function stamp(time: string): string {
  const at = new Date(time);
  const two = (value: number) => String(Math.floor(Math.abs(value))).padStart(2, "0");
  const apart = -at.getTimezoneOffset();
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}:${two(at.getSeconds())}${apart < 0 ? "-" : "+"}${two(apart / 60)}:${two(apart % 60)}`;
}

/** The most events one file takes. */
const mostRows = 100_000;

/** The columns turned on or off by hand, over how they begin. */
function readTurned(kept?: string): Record<string, boolean> {
  try {
    return (kept && JSON.parse(localStorage.getItem(kept) ?? "null")) || {};
  } catch {
    return {};
  }
}

export function LogPage({ path, file, filters, first, heads, wide, columns, over, read, notify, open }: {
  path: string; file: string; filters: Filter[]; /** What narrows it as it opens. */ first?: Filtered; heads: LogHead[]; wide?: boolean;
  /** Where this browser keeps which columns are shown, of a log whose columns are chosen. */ columns?: string;
  /** What stands over its filters. */ over?: ReactNode;
  read: (on: Filtered, asked: LogAsked) => Promise<{ lines: LogLine[]; next?: string }>;
} & Pick<ScreenProps, "notify" | "open">) {
  const [on, setOn] = useState<Filtered>(() => ({ date: dates(day(-7), ""), ...first }));
  const [way, setWay] = useState<Way>("filters");
  // The conditions as they are put together, and as they were last searched by.
  const [group, setGroup] = useState<{ group: Group; from: string } | null>(null);
  const [searched, setSearched] = useState<Written | null>(null);
  const [size, setSize] = useState(50);
  const [busy, setBusy] = useState(false);
  const [shown, setShown] = useState<LogLine | null>(null);
  const [turned, setTurned] = useState(() => readTurned(columns));
  const [choosing, setChoosing] = useState<{ end: number; y: number } | null>(null);
  const shows = (head: LogHead) => head.fixed || (turned[head.label] ?? !head.off);
  const seen = heads.flatMap((head, at) => (shows(head) ? [{ ...head, at }] : []));
  const turn = (head: LogHead) => {
    const next = { ...turned, [head.label]: !shows(head) };
    setTurned(next);
    localStorage.setItem(columns!, JSON.stringify(next));
  };
  const title = t(logs.find(([each]) => each === path)![1]);
  // A log is asked by conditions where every filter says what its column is asked for by.
  const conditioned = filters.every((filter) => filter.field);
  const turnTo = (to: Way) => {
    const from = JSON.stringify(on);
    // The filters as they are now are the conditions to begin with; what was put together of the same ones stays.
    if (to === "conditions" && group?.from !== from) {
      const begun = fromFilters(filters, on);
      setGroup({ group: begun, from });
      setSearched(Object.keys(on).length ? written(begun, filters) : null);
    }
    setWay(to);
  };
  const asked = (pageToken: string, most: number): LogAsked => {
    if (way === "conditions") return { startTime: "", endTime: "", userKey: "all", conditions: searched ? JSON.stringify(searched) : "", pageToken, most };
    const { from, to } = span(on.date?.value);
    return {
      startTime: from && new Date(`${from}T00:00:00`).toISOString(), endTime: to && new Date(`${to}T23:59:59.999`).toISOString(), userKey: on.actor?.value ?? "all", conditions: "", pageToken, most,
    };
  };
  // What the filters say goes for them alone.
  const narrowed = way === "filters" ? on : {};
  const looksAt = JSON.stringify([way === "filters" ? on : searched, size]);
  const pages = usePages<LogLine>(looksAt, (pageToken) => read(narrowed, asked(pageToken, size)).then(({ lines, next }) => ({ rows: lines, nextPageToken: next })), notify);
  const take = async () => {
    setBusy(true);
    try {
      const rows: string[][] = [];
      let more = false;
      for (let pageToken = ""; ;) {
        const page = await read(narrowed, asked(pageToken, 1000));
        rows.push(...page.lines.map((line) => line.facts.map(([, value]) => value)));
        if (!page.next) break;
        // Past the most a file takes, the rest is another period's export, and that is said.
        if (rows.length >= mostRows) {
          more = true;
          break;
        }
        pageToken = page.next;
      }
      more ||= rows.length > mostRows;
      if (pages.rows?.length) downloadCsv(file, [pages.rows[0].facts.map(([name]) => name), ...rows.slice(0, mostRows)]);
      if (more) notify(t("admin.log.exportCut", { count: mostRows }));
    } catch (error) {
      failed(notify)(error);
    }
    setBusy(false);
  };
  const cell = (line: LogLine, at: number): ReactNode => {
    const value = line.cells[at];
    if (heads[at].kind === "opens") return <button className="ac-link" title={value} onClick={() => setShown(line)}>{value}</button>;
    return heads[at].kind === "actor" && value ? <span className="ac-filter">{value}</span> : value;
  };
  const from = (pages.page - 1) * size;
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.reporting") }, { name: title }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <Icon name="search" size={20} />
            <Pick value={path} aria-label={t("admin.log.source")} onChange={(event) => open(event.target.value)}>
              {logs.map(([each, name]) => <option key={each} value={each}>{t(name)}</option>)}
            </Pick>
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("admin.log.span")}</p>
          {over}
          {conditioned && (
            <div className="ac-tabs ac-log-ways" role="tablist">
              {(Object.keys(ways) as Way[]).map((each) => <button key={each} role="tab" aria-selected={way === each} onClick={() => turnTo(each)}>{t(ways[each])}</button>)}
            </div>
          )}
          {way === "conditions" && group
            ? <LogConditions group={group.group} change={(next) => setGroup({ ...group, group: next })} filters={filters} search={() => setSearched(written(group.group, filters))} notify={notify} />
            : <Filters filters={filters} on={on} change={setOn} notify={notify} />}
          <p className="ac-results">
            {Boolean(pages.rows?.length) && t("admin.log.showing", { from: from + 1, to: from + pages.rows!.length })}
            <button className="ac-link" disabled={busy || !pages.rows?.length} onClick={() => void take()}>{t("admin.log.export")}</button>
          </p>
          <div className="ac-wide">
            <table className={`ac-table ac-log${wide ? " wide" : ""}`}>
              <thead>
                <tr>
                  {seen.map((head) => <th key={head.label}>{t(head.label)}</th>)}
                  {columns && (
                    <th className="ac-row-acts">
                      <button className="icon-button small" aria-haspopup="menu" title={t("admin.drive.columns")} aria-label={t("admin.drive.columns")} onClick={(event) => {
                        const box = event.currentTarget.getBoundingClientRect();
                        setChoosing({ end: endOf(box), y: box.bottom });
                      }}><Icon name="grid" size={18} /></button>
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {pages.rows?.length === 0 && <tr><td colSpan={seen.length + (columns ? 1 : 0)} className="muted">{t("admin.log.none")}</td></tr>}
                {pages.rows?.map((line) => (
                  <tr key={line.id}>
                    {seen.map((head) => <td key={head.label} className={head.kind}>{cell(line, head.at)}</td>)}
                    {columns && <td className="ac-row-acts" />}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <PageFoot pages={pages} size={size} setSize={setSize} />
        </section>
      </div>
      {choosing && <Menu end={choosing.end} y={choosing.y} onClose={() => setChoosing(null)} label={t("admin.drive.columns")}
        items={heads.filter((head) => !head.fixed).map((head) => ({ label: t(head.label), checked: shows(head), onSelect: () => turn(head) }))} />}
      {shown && <Event facts={shown.facts} close={() => setShown(null)} />}
    </>
  );
}

/** One event beside the list, all that is kept of it. */
function Event({ facts, close }: { facts: LogLine["facts"]; close: () => void }) {
  useKeyboardBack();
  useEffect(() => {
    const key = (event: KeyboardEvent) => event.key === "Escape" && close();
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  return (
    <div className="scrim ac-beside" onMouseDown={(event) => event.target === event.currentTarget && close()}>
      <aside role="dialog" aria-modal="true" aria-label={t("admin.log.details")}>
        <header><button autoFocus className="icon-button small" aria-label={t("admin.close")} onClick={close}><Icon name="close" size={20} /></button><h2>{t("admin.log.details")}</h2></header>
        <dl>{facts.filter(([, value]) => value).map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>
      </aside>
    </div>
  );
}
