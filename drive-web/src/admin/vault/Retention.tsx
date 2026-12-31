// The console's retention rules: the default rule, which keeps what no other is
// for, rules for a unit or for shared drives, and whose rules count for a file
// shared with others. Nothing is kept past its time, and nothing deleted before
// it, until a rule says so.
import { useCallback, useEffect, useState } from "react";
import { Boxes } from "@leafen/shared-web/boxFault";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { NumberBox } from "@leafen/shared-web/numberBox";
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { language, t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import type { Label } from "../../labels/labelsApi";
import { Pick } from "../../OnePick";
import { labelAdminApi } from "../labels/labelAdminApi";
import { Crumbs, UnitPicker } from "../parts";
import { bareId, failed, unitName, type AdminData, type Notify, type ScreenProps } from "../useAdmin";
import { whatGoes } from "./retentionGoes";
import { vaultApi, type RetentionRule } from "./vaultApi";
import "./vault.css";
import { labelled, listed } from "../../i18n/joined";
import { labelSaid } from "../protection/protectionWords";

const starts: Record<string, MessageKey> = { MODIFIED: "vault.from.modified", CREATED: "vault.from.created", TRASHED: "vault.from.trashed", LABEL: "vault.from.label" };

const daysFrom: Record<string, MessageKey> = { MODIFIED: "vault.daysFromModified", CREATED: "vault.daysFromCreated", TRASHED: "vault.daysFromTrashed", LABEL: "vault.daysFromLabel" };

/** A rule's label condition in words: its labels by name, joined as it joins them (protectionWords.ts conditionSaid). */
const conditionSaid = (condition: string, labels: Label[]) => condition
  .replace(/\s*&&\s*/g, " AND ").replace(/\s*\|\|\s*/g, " OR ").replace(/!\s*/g, "NOT ")
  .replace(/label\.is\('([^']*)'\)/g, (_, named: string) => labelSaid(labels, ...(named.split("/") as [string, string?, string?])));

/** Whom a rule is for, in a line; of the files with which label, once the `labels` are read. */
export function scopeSaid(data: AdminData, rule: RetentionRule, labels?: Label[] | null): string {
  const label = rule.labelCondition && labels ? ` · ${labelled(t("dlp.label"), conditionSaid(rule.labelCondition, labels))}` : "";
  return `${placeSaid(data, rule)}${label}`;
}

function placeSaid(data: AdminData, rule: RetentionRule): string {
  if (rule.scope === "DEFAULT") return t("vault.scope.default");
  if (rule.scope === "ALL_SHARED_DRIVES") return t("vault.scope.allDrives");
  if (rule.scope === "SHARED_DRIVES") return listed((rule.sharedDriveIds ?? []).map((id) => data.drives.find((drive) => drive.id === id)?.name ?? id));
  const unit = data.units.find((each) => bareId(each) === rule.orgUnitId);
  return `${unit ? unitName(data, unit) : t("dlp.unitGone")}${rule.includeSharedDrives ? ` · ${t("vault.withDrives")}` : ""}`;
}

/** How long a rule keeps, in a line; from which date of a label, once the `labels` are read. */
export function periodSaid(rule: RetentionRule, labels?: Label[] | null): string {
  if (!rule.retentionDays) return t("vault.forever");
  const said = t(daysFrom[rule.startOfPeriod ?? "MODIFIED"], { days: rule.retentionDays, count: rule.retentionDays });
  const [id, fieldId] = (rule.startOfPeriod === "LABEL" && labels && rule.labelDateField?.split("/")) || [];
  const field = labels?.find((label) => label.id === id)?.fields.find((each) => each.id === fieldId);
  return id && labels ? `${said} (${labelSaid(labels, id)}${field ? ` · ${field.properties.displayName}` : ""})` : said;
}

export function Retention({ data, notify }: ScreenProps) {
  const [kept, setKept] = useState<{ rules: RetentionRule[]; useCollaboratorsRules: boolean } | null>(null);
  const [editing, setEditing] = useState<RetentionRule | null>(null);
  const [removing, setRemoving] = useState<RetentionRule | null>(null);
  // The owner's rules alone being chosen, while what only another's rule keeps would go.
  const [leaving, setLeaving] = useState(false);
  const load = useCallback(() => void vaultApi.rules().then(setKept, failed(notify)), []);
  useEffect(load, [load]);
  // By the names the rules' labels go by in the list, and in a rule's own window.
  const [labels, setLabels] = useState<Label[] | null>(null);
  useEffect(() => void labelAdminApi.list().then(setLabels, () => undefined), []);
  const standard = kept?.rules.find((rule) => rule.scope === "DEFAULT");
  const own = kept?.rules.filter((rule) => rule.scope !== "DEFAULT") ?? [];
  const run = (work: Promise<unknown>, said: string) => void work.then(() => (notify(said), setRemoving(null), load()), failed(notify));
  const follow = (collaborators: boolean) => {
    setLeaving(false);
    run(vaultApi.useCollaborators(collaborators), t("admin.saved"));
  };
  const row = (rule: RetentionRule) => (
    <tr key={rule.id} className="ac-opens" onClick={() => setEditing(rule)}>
      <td><button className="ac-link">{scopeSaid(data, rule, labels)}</button></td>
      <td>{periodSaid(rule, labels)}</td>
      <td>{rule.retentionDays ? t(rule.purgeAll ? "vault.thenAll" : "vault.thenDeleted") : ""}</td>
      <td>{rule.updateTime && formatWhen(rule.updateTime)}</td>
      <td className="ac-row-acts" onClick={(event) => event.stopPropagation()}><button className="text-button" onClick={() => setRemoving(rule)}>{t("admin.delete")}</button></td>
    </tr>
  );
  const head = <thead><tr><th>{t("dlp.scope")}</th><th>{t("vault.period")}</th><th>{t("vault.then")}</th><th>{t("dlp.changed")}</th><th /></tr></thead>;
  return (
    <>
      <Crumbs steps={[{ name: t("vault.title") }, { name: t("vault.retention") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("vault.defaultRule")}</h2>
            {kept && !standard && <button className="ac-link" onClick={() => setEditing({ id: "", scope: "DEFAULT" })}>{t("vault.makeDefault")}</button>}
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("vault.about")}</p>
          <table className="ac-table">{head}<tbody>{standard ? row(standard) : kept && <tr><td colSpan={5} className="muted">{t("vault.noDefault")}</td></tr>}</tbody></table>
        </section>
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("vault.customRules")}</h2>
            <button className="ac-link" onClick={() => setEditing({ id: "", scope: "ORG_UNIT", orgUnitId: bareId(data.root) })}>{t("admin.unit.make")}</button>
          </header>
          <table className="ac-table">{head}<tbody>{own.length ? own.map(row) : kept && <tr><td colSpan={5} className="muted">{t("vault.noCustom")}</td></tr>}</tbody></table>
        </section>
        <section className="ac-box">
          <header className="ac-settings-head"><h2>{t("vault.settings")}</h2></header>
          <div className="vault-settings">
            <fieldset className="ac-field" disabled={!kept}>
              <legend>{t("vault.collaborators")}</legend>
              {[true, false].map((on) => (
                <label key={String(on)} className="ac-choice">
                  <input type="radio" name="collaborators" checked={kept?.useCollaboratorsRules === on}
                    onChange={() => (!on && kept?.rules.some((rule) => rule.scope === "ORG_UNIT") ? setLeaving(true) : follow(on))} />
                  {t(on ? "vault.collaboratorsOn" : "vault.collaboratorsOff")}
                </label>
              ))}
            </fieldset>
          </div>
        </section>
      </div>
      <Boxes>
        {editing && <RuleDialog key={editing.id} data={data} every={labels ?? []} rule={editing} rules={kept?.rules ?? []} notify={notify} close={() => setEditing(null)}
          done={() => (setEditing(null), notify(t("admin.saved")), load())} />}
      </Boxes>
      {removing && (
        <Dialog title={t("vault.removeRule")} onClose={() => setRemoving(null)} actions={
          <>
            <button className="text-button" onClick={() => setRemoving(null)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => run(vaultApi.removeRule(removing.id), t("vault.ruleRemoved"))}>{t("admin.delete")}</button>
          </>
        }>
          <p>{t("vault.removeRuleBody", { scope: scopeSaid(data, removing, labels) })}</p>
        </Dialog>
      )}
      {leaving && (
        <Dialog title={t("vault.ownersOnlyAsk")} onClose={() => setLeaving(false)} actions={
          <>
            <button className="text-button" onClick={() => setLeaving(false)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => follow(false)}>{t("admin.save")}</button>
          </>
        }>
          <p>{t("vault.goesAtOnce")}</p>
        </Dialog>
      )}
    </>
  );
}

function RuleDialog({ data, every, rule: given, rules, close, done, notify }: {
  data: AdminData;
  every: Label[];
  rule: RetentionRule;
  rules: RetentionRule[];
  close: () => void;
  done: () => void;
  notify: Notify;
}) {
  const [rule, setRule] = useState(given);
  const labels = every.filter((label) => label.lifecycle.state === "PUBLISHED");
  const [agreed, setAgreed] = useState(false);
  const set = (part: Partial<RetentionRule>) => {
    setRule({ ...rule, ...part });
    setAgreed(false);
  };
  const dates = labels.flatMap((label) =>
    label.fields.filter((field) => field.dateOptions).map((field) => ({ key: `${label.id}/${field.id}`, name: `${label.properties.title} · ${field.properties.displayName}` })));
  const limited = rule.retentionDays !== undefined;
  const days = rule.retentionDays ?? 1;
  const whole = days >= 1 && days <= 36500 && (rule.scope !== "SHARED_DRIVES" || Boolean(rule.sharedDriveIds?.length)) && (rule.startOfPeriod !== "LABEL" || Boolean(rule.labelDateField));
  // The label a rule asks for is its condition's own words. A condition this list has none of — several labels joined, or
  // an option of one, as an app or an agent may ask — stands in it as it is, not as none.
  const asksFor = (label: Label) => `label.is('${label.id}')`;
  const condition = rule.labelCondition ?? "";
  const others = [...new Set([given.labelCondition ?? "", condition])].filter((one) => one && !labels.some((label) => asksFor(label) === one));
  const goes = whatGoes(rule, given.id ? given : undefined, rules);
  const live = data.drives.filter((drive) => drive.status === "ACTIVE" || rule.sharedDriveIds?.includes(drive.id));
  return (
    <Dialog title={t(given.scope === "DEFAULT" ? "vault.defaultRule" : given.id ? "dlp.edit" : "vault.newRule")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!whole || (limited && !agreed)} onClick={() => void vaultApi.saveRule(rule).then(done, failed(notify))}>{t(given.id ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form vault-form">
        {rule.scope !== "DEFAULT" && (
          <fieldset className="ac-field" disabled={Boolean(given.id)}>
            <legend>{t("dlp.scope")}</legend>
            {(["ORG_UNIT", "ALL_SHARED_DRIVES", "SHARED_DRIVES"] as const).map((scope) => (
              <label key={scope} className="ac-choice">
                <input type="radio" name="scope" checked={rule.scope === scope}
                  onChange={() => set({ scope, orgUnitId: scope === "ORG_UNIT" ? bareId(data.root) : undefined, sharedDriveIds: undefined, includeSharedDrives: undefined })} />
                {t(scope === "ORG_UNIT" ? "vault.scope.unit" : scope === "ALL_SHARED_DRIVES" ? "vault.scope.allDrives" : "vault.scope.drives")}
              </label>
            ))}
          </fieldset>
        )}
        {rule.scope === "ORG_UNIT" && (
          <>
            <UnitPicker data={data} value={rule.orgUnitId ?? ""} onChange={(orgUnitId) => set({ orgUnitId })} label={t("vault.scope.unit")} />
            <label className="ac-choice"><input type="checkbox" checked={rule.includeSharedDrives === true} onChange={(event) => set({ includeSharedDrives: event.target.checked })} />{t("vault.withDrives")}</label>
          </>
        )}
        {rule.scope === "SHARED_DRIVES" && (
          <div className="ac-checks">
            {live.map((drive) => (
              <label key={drive.id} className="ac-choice">
                <input type="checkbox" checked={rule.sharedDriveIds?.includes(drive.id) ?? false}
                  onChange={(event) => set({ sharedDriveIds: event.target.checked ? [...(rule.sharedDriveIds ?? []), drive.id] : rule.sharedDriveIds?.filter((id) => id !== drive.id) })} />{drive.name}
              </label>
            ))}
            {!live.length && <span className="muted">{t("admin.drive.none")}</span>}
          </div>
        )}
        {rule.scope !== "DEFAULT" && (labels.length > 0 || others.length > 0) && (
          <label>{t("vault.labelCondition")}
            <Pick value={condition} onChange={(event) => set({ labelCondition: event.target.value })}>
              <option value="">{t("vault.anyLabel")}</option>
              {labels.map((each) => <option key={each.id} value={asksFor(each)}>{each.properties.title}</option>)}
              {others.map((one) => <option key={one} value={one}>{conditionSaid(one, every)}</option>)}
            </Pick>
          </label>
        )}
        <fieldset className="ac-field">
          <legend>{t("vault.howLong")}</legend>
          <label className="ac-choice"><input type="radio" name="long" checked={!limited} onChange={() => set({ retentionDays: undefined, purgeAll: undefined, startOfPeriod: undefined })} />{t("vault.forever")}</label>
          <label className="ac-choice"><input type="radio" name="long" checked={limited} onChange={() => set({ retentionDays: 365, startOfPeriod: "MODIFIED", purgeAll: false })} />{t("vault.period")}</label>
          {limited && (
            <div className="ac-choice-under">
              <label className="vault-days">{t("vault.days")}<NumberBox whole least={1} most={36500} language={language()} value={rule.retentionDays || null} onNumber={(kept) => set({ retentionDays: kept ?? 0 })} /></label>
              <label className="vault-days">{t("vault.start")}
                <Pick value={rule.startOfPeriod} onChange={(event) => set({ startOfPeriod: event.target.value as RetentionRule["startOfPeriod"], labelDateField: undefined })}>
                  {Object.entries(starts).filter(([key]) => key !== "LABEL" || dates.length > 0 || rule.startOfPeriod === "LABEL").map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
                </Pick>
              </label>
              {rule.startOfPeriod === "LABEL" && (
                <Pick value={rule.labelDateField ?? ""} aria-label={t("vault.from.label")} onChange={(event) => set({ labelDateField: event.target.value })}>
                  <option value="" disabled>{t("dlp.choose")}</option>
                  {dates.map((date) => <option key={date.key} value={date.key}>{date.name}</option>)}
                </Pick>
              )}
              <span className="vault-then">{t("vault.then")}</span>
              {[false, true].map((all) => (
                <label key={String(all)} className="ac-choice"><input type="radio" name="then" checked={Boolean(rule.purgeAll) === all} onChange={() => set({ purgeAll: all })} />{t(all ? "vault.thenAll" : "vault.thenDeleted")}</label>
              ))}
            </div>
          )}
        </fieldset>
        {goes.length > 0 && <p id="vault-goes" className="vault-goes">{joinSentences(goes.map((word) => t(word)))}</p>}
        {limited && (
          <label className="ac-choice vault-agree">
            <input type="checkbox" checked={agreed} aria-describedby={goes.length > 0 ? "vault-goes" : undefined} onChange={(event) => setAgreed(event.target.checked)} />
            {t(rule.purgeAll ? "vault.agreeAll" : "vault.agree")}
          </label>
        )}
      </div>
    </Dialog>
  );
}
