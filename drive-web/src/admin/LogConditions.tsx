// What a log is asked for as conditions: each a column, how it is asked for and
// a value, joined by and or by or, and groups of them inside one another. The
// filters on are taken over as conditions that must all be met.
import { useEffect, useRef, useState } from "react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import type { LogConditions as Written, LogTest } from "../logWire.generated";
import { Pick } from "../OnePick";
import type { AdminUser } from "./adminApi";
import { span, type Filter, type Filtered } from "./Filters";
import { PersonField } from "./parts";
import type { Notify } from "./useAdmin";

/** What a log is narrowed by: `field` is what the server is asked for it by as a condition. */
export type LogFilter = Filter & { field: string };
type Operator = LogTest["operator"];
type Test = { key: number; of?: undefined; filter: string; operator: Operator; value: string; person?: AdminUser };
/** Conditions and groups of them, and how they are joined; `key` is each one's own on the screen. */
export type Group = { key: number; op: "and" | "or"; of: (Test | Group)[] };

/** How far groups go inside one another, the outermost counted, and how many conditions there are in all: what the server takes. */
const levels = 3;
const most = 50;

const said = { is: "labels.by.eq", is_not: "labels.by.ne", contains: "labels.by.has", not_contains: "labels.by.lacks", after: "labels.by.since", before: "labels.by.until" } satisfies Record<Operator, MessageKey>;

/** How a filter's column may be asked for, the first at first. */
const operators = (filter: Filter): Operator[] => (filter.kind === "dates" ? ["after", "before"] : filter.kind === "text" && filter.words ? ["contains", "not_contains", "is", "is_not"] : ["is", "is_not"]);

let last = 0;
const fresh = (filter: Filter, value = "", operator = operators(filter)[0], person?: AdminUser): Test => ({ key: ++last, filter: filter.id, operator, value, person });

/** The filters on as conditions that must all be met. */
export function fromFilters(filters: LogFilter[], on: Filtered): Group {
  const tests = filters.filter((filter) => on[filter.id]).flatMap((filter): Test[] => {
    const { value, person } = on[filter.id];
    if (filter.kind !== "dates") return [fresh(filter, value, undefined, person)];
    const { from, to } = span(value);
    return [...(from ? [fresh(filter, from, "after")] : []), ...(to ? [fresh(filter, to, "before")] : [])];
  });
  return { key: ++last, op: "and", of: tests };
}

const testsOf = (group: Group): Test[] => group.of.flatMap((each) => (each.of ? testsOf(each) : [each]));

/** The conditions as the server takes them, a day by the person's own clock: its first moment on, or till its last. */
export function written(group: Group, filters: LogFilter[]): Written | null {
  const of = group.of.flatMap((each): Written[] => {
    if (each.of) return [written(each, filters) ?? []].flat();
    const filter = filters.find(({ id }) => id === each.filter)!;
    const value = filter.kind === "dates" ? new Date(`${each.value}T${each.operator === "after" ? "00:00:00" : "23:59:59.999"}`).toISOString() : each.value.trim();
    return [{ test: { field: filter.field, operator: each.operator, value } }];
  });
  return of.length ? { op: group.op, of } : null;
}

export function LogConditions({ group, change, filters, search, notify }: { group: Group; change: (group: Group) => void; filters: LogFilter[]; search: () => void; notify: Notify }) {
  const form = useRef<HTMLFormElement>(null);
  // Said once a search is asked for: which conditions have no value yet.
  const [missing, setMissing] = useState(false);
  // The keyboard goes to a condition put in, or, where one was taken out, to putting one in.
  const aim = useRef("");
  useEffect(() => {
    if (aim.current) form.current?.querySelector<HTMLElement>(aim.current)?.focus();
    aim.current = "";
  }, [group]);
  const ask = () => {
    const empty = testsOf(group).find((test) => !test.value.trim());
    setMissing(Boolean(empty));
    if (!empty) return search();
    form.current?.querySelector<HTMLElement>(`[data-condition="${empty.key}"] .ac-when-value :is(input, select)`)?.focus();
  };
  return (
    <form ref={form} className="ac-when" noValidate onSubmit={(event) => (event.preventDefault(), ask())}>
      <Joined group={group} change={change} filters={filters} notify={notify} missing={missing} aim={(at) => void (aim.current = at)} all={testsOf(group).length} level={1} />
      <div className="ac-when-foot"><button className="text-button primary">{t("vault.run")}</button></div>
    </form>
  );
}

type Within = { filters: Filter[]; notify: Notify; missing: boolean; /** Where the keyboard goes once the change is drawn. */ aim: (at: string) => void; /** How many conditions there are in all. */ all: number };

/** The conditions of a group and how they are joined. */
function Joined({ group, change, off, level, ...within }: Within & { group: Group; change: (group: Group) => void; off?: () => void; level: number }) {
  const put = (key: number, next?: Test | Group) => change({ ...group, of: next ? group.of.map((each) => (each.key === key ? next : each)) : group.of.filter((each) => each.key !== key) });
  // The last of a group gone, the group goes too.
  const without = (key: number) => {
    if (off && group.of.length === 1) return off();
    within.aim(`[data-group="${group.key}"] > .ac-when-adds button`);
    put(key);
  };
  const add = (as: (test: Test) => Test | Group) => {
    const test = fresh(within.filters.find(({ kind }) => kind !== "dates")!);
    within.aim(`[data-condition="${test.key}"] select`);
    change({ ...group, of: [...group.of, as(test)] });
  };
  return (
    <div className={`ac-when-group${level > 1 ? " inside" : ""}`} role="group" data-group={group.key} aria-label={t("dlp.condition")}>
      {(group.of.length > 1 || level > 1) && (
        <div className="ac-when-join">
          <Pick value={group.op} aria-label={t("dlp.join")} onChange={(event) => change({ ...group, op: event.target.value as Group["op"] })}>
            <option value="and">{t("dlp.and")}</option>
            <option value="or">{t("dlp.or")}</option>
          </Pick>
          {off && <button type="button" className="icon-button small" title={t("dlp.removeGroup")} aria-label={t("dlp.removeGroup")} onClick={off}><Icon name="trash" size={18} /></button>}
        </div>
      )}
      {group.of.map((each) => (each.of
        ? <Joined key={each.key} {...within} group={each} change={(next) => put(each.key, next)} off={() => without(each.key)} level={level + 1} />
        : <Condition key={each.key} {...within} test={each} change={(next) => put(each.key, next)} off={() => without(each.key)} />))}
      {within.all < most && (
        <div className="ac-when-adds">
          <button type="button" className="text-button" onClick={() => add((test) => test)}>{t("dlp.addCondition")}</button>
          {level < levels && within.all > 1 && (
            <button type="button" className="text-button" onClick={() => add((test) => ({ key: ++last, op: group.op === "and" ? "or" : "and", of: [test] }))}>{t("dlp.addGroupOf")}</button>
          )}
        </div>
      )}
    </div>
  );
}

function Condition({ test, change, off, filters, notify, missing }: Omit<Within, "aim" | "all"> & { test: Test; change: (test: Test) => void; off: () => void }) {
  const filter = filters.find(({ id }) => id === test.filter)!;
  const wrong = missing && !test.value.trim();
  return (
    <div className="ac-when-line" data-condition={test.key} role="group" aria-label={t(filter.label)}>
      <Pick value={test.filter} aria-label={t("labels.field")} onChange={(event) => change({ ...fresh(filters.find(({ id }) => id === event.target.value)!), key: test.key })}>
        {filters.map((each) => <option key={each.id} value={each.id}>{t(each.label)}</option>)}
      </Pick>
      <Pick value={test.operator} aria-label={t("labels.compare")} onChange={(event) => change({ ...test, operator: event.target.value as Operator })}>
        {operators(filter).map((each) => <option key={each} value={each}>{t(said[each])}</option>)}
      </Pick>
      <span className={`ac-when-value${wrong ? " wrong" : ""}`}>
        {filter.kind === "person" ? (
          <PersonField value={test.person ?? null} label={t(filter.label)} notify={notify}
            onChange={(person) => change({ ...test, value: person?.id ?? "", person: person ?? undefined })} />
        ) : filter.kind === "choice" ? (
          <Pick value={test.value} aria-label={t(filter.label)} aria-invalid={wrong} onChange={(event) => change({ ...test, value: event.target.value })}>
            <option value="" disabled>{t("dlp.choose")}</option>
            {filter.options.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
          </Pick>
        ) : (
          <input type={filter.kind === "dates" ? "date" : "text"} maxLength={1000} value={test.value} aria-label={t(filter.label)} aria-invalid={wrong}
            onChange={(event) => change({ ...test, value: event.target.value })} />
        )}
      </span>
      <button type="button" className="icon-button small" title={t("dlp.removeCondition")} aria-label={t("dlp.removeCondition")} onClick={off}><Icon name="trash" size={18} /></button>
    </div>
  );
}
