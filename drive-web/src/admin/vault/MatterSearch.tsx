// A matter's search: whose files, what is in them and when they were last
// changed, all of them or those on hold; deleted ones are found while they are
// kept. A search is saved by name, or what it finds exported as it is, or as it
// was on a day.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, downloadFrom } from "../../api";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen, kindName, kindOf } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { listed } from "../../i18n/joined";
import { Icon } from "../../icons";
import { Pick } from "../../OnePick";
import { saidOf } from "../../refusals";
import { called, PersonField, UnitPicker } from "../parts";
import { bareId, failed, shownBytes, type ScreenProps } from "../useAdmin";
import { refused } from "./Matters";
import { vaultApi, type FoundFile, type Matter, type SavedQuery, type VaultQuery } from "./vaultApi";

const fresh: VaultQuery = { corpus: "DRIVE", dataScope: "ALL_DATA", method: "ACCOUNT", accountInfo: { emails: [] }, driveOptions: { sharedDrivesOption: "INCLUDED" } };
const states: Record<FoundFile["state"], MessageKey> = { ACTIVE: "vault.file.active", TRASHED: "vault.file.trashed", DELETED: "vault.file.deleted" };
const dayOf = (time = "") => (time ? new Date(time).toLocaleDateString("sv-SE") : "");
/** The start of a day by the person's own clock, or of the one after it. */
const startOf = (day: string, after = 0) => {
  if (!day) return undefined;
  const at = new Date(`${day}T00:00:00`);
  at.setDate(at.getDate() + after);
  return at.toISOString();
};

/** What a search asks, in words that are the same for two that ask the same. */
const asksOf = ({ dataScope, method, accountInfo, orgUnitInfo, sharedDriveInfo, terms, startTime, endTime, driveOptions }: VaultQuery) => JSON.stringify([
  dataScope, method, method === "ACCOUNT" ? accountInfo?.emails : method === "ORG_UNIT" ? orgUnitInfo?.orgUnitId : sharedDriveInfo?.sharedDriveIds,
  terms?.trim() ?? "", startTime, endTime, method === "SHARED_DRIVE" ? "" : driveOptions?.sharedDrivesOption, driveOptions?.versionDate,
]);

export function MatterSearch({ data, matter, notify, exported }: ScreenProps & { matter: Matter; exported: () => void }) {
  const [query, setQuery] = useState<VaultQuery>(fresh);
  const [names, setNames] = useState<Record<string, string>>({});
  const [until, setUntil] = useState("");
  // What a search found shows only while the form asks for the same: never one person's files under another's name.
  const [answered, setFound] = useState<{ query: VaultQuery; files: FoundFile[]; count?: string; next?: string; without?: string[] } | null>(null);
  const found = answered && asksOf(answered.query) === asksOf(query) ? answered : null;
  /** Why the search the form asks for was refused, beside it for as long as it asks for that. */
  const [wrong, setWrong] = useState<{ asks: string; error: unknown } | null>(null);
  const turn = useRef(0);
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState<SavedQuery[]>([]);
  const [naming, setNaming] = useState<"save" | "export" | null>(null);
  const load = useCallback(() => void vaultApi.queries(matter.matterId).then(setSaved, () => undefined), [matter.matterId]);
  useEffect(load, [load]);
  const set = (part: Partial<VaultQuery>) => setQuery({ ...query, ...part });
  const options = (part: VaultQuery["driveOptions"]) => set({ driveOptions: { ...query.driveOptions, ...part } });
  const emails = query.accountInfo?.emails ?? [];
  const drives = query.sharedDriveInfo?.sharedDriveIds ?? [];
  const whole = query.method === "ACCOUNT" ? emails.length > 0 : query.method === "SHARED_DRIVE" ? drives.length > 0 : true;
  const run = async (asked: VaultQuery, pageToken = "") => {
    const mine = (turn.current += 1);
    setBusy(true);
    setWrong(null);
    try {
      const answer = await vaultApi.search(matter.matterId, asked, pageToken);
      if (mine !== turn.current) return;
      setFound((now) => ({
        query: asked, files: pageToken ? [...(now?.files ?? []), ...answer.files] : answer.files,
        count: pageToken ? now?.count : answer.count, next: answer.nextPageToken, without: answer.leftOutApps,
      }));
    } catch (error) {
      if (mine !== turn.current) return;
      // More of what was found is asked for under it: what shows of it stays.
      if (pageToken) notify(whyOf(error));
      else (setFound(null), setWrong({ asks: asksOf(asked), error }));
    }
    setBusy(false);
  };
  /** A refusal's words, people in it by the names the form has them by. */
  const whyOf = (error: unknown) => saidOf(error instanceof ApiError && error.about.length
    ? new ApiError(error.status, error.reason, error.english, error.about.map((one) => names[one] ?? one), error.gone) : error, { ...refused, invalid: "vault.badSearch" });
  // Downloaded as every file of the drive is: at an address the browser
  // takes straight to the disk, however large the file.
  const look = async (file: FoundFile) => {
    try {
      downloadFrom(await vaultApi.fileLink(matter.matterId, file.id), file.name);
    } catch (error) {
      failed(notify)(error);
    }
  };
  return (
    <div className="vault-search">
      {saved.length > 0 && (
        <label className="vault-saved">{t("vault.saved")}
          <Pick value="" onChange={(event) => {
            const one = saved.find((each) => each.savedQueryId === event.target.value);
            if (!one) return;
            // As it was saved: what it leaves out is what the server takes it for, not what a new search starts with.
            const asked: VaultQuery = { ...fresh, accountInfo: undefined, driveOptions: { sharedDrivesOption: "NOT_INCLUDED" }, ...one.query };
            setQuery(asked);
            setNames({ ...names, ...Object.fromEntries((one.leafenPeople ?? []).map((person) => [person.accountId, person.displayName || person.email])) });
            setUntil(dayOf(one.query.endTime && new Date(new Date(one.query.endTime).getTime() - 1).toISOString()));
            void run(asked);
          }}>
            <option value="" disabled>{t("dlp.choose")}</option>
            {saved.map((each) => <option key={each.savedQueryId} value={each.savedQueryId}>{each.displayName}</option>)}
          </Pick>
        </label>
      )}
      <form className="ac-form vault-ask" onSubmit={(event) => (event.preventDefault(), whole && void run(query))}>
        <label>{t("vault.source")}
          <Pick value={query.dataScope} onChange={(event) => set({ dataScope: event.target.value as VaultQuery["dataScope"] })}>
            <option value="ALL_DATA">{t("vault.allData")}</option>
            <option value="HELD_DATA">{t("vault.heldData")}</option>
          </Pick>
        </label>
        <label>{t("vault.entity")}
          <Pick value={query.method} onChange={(event) => {
            const method = event.target.value as VaultQuery["method"];
            set({
              method, accountInfo: method === "ACCOUNT" ? { emails: [] } : undefined, orgUnitInfo: method === "ORG_UNIT" ? { orgUnitId: bareId(data.root) } : undefined,
              sharedDriveInfo: method === "SHARED_DRIVE" ? { sharedDriveIds: [] } : undefined,
            });
          }}>
            <option value="ACCOUNT">{t("vault.accounts")}</option>
            <option value="ORG_UNIT">{t("vault.scope.unit")}</option>
            <option value="SHARED_DRIVE">{t("drives.title")}</option>
          </Pick>
        </label>
        <div className="vault-whom">
          {query.method === "ACCOUNT" && (
            <>
              <PersonField value={null} label={t("admin.users.pick")} notify={notify} onChange={(person) => {
                if (!person || emails.includes(person.id)) return;
                setNames({ ...names, [person.id]: called(person) });
                set({ accountInfo: { emails: [...emails, person.id] } });
              }} />
              <div className="ac-chosen">
                {emails.map((email) => (
                  <span key={email} className="ac-filter">{names[email] ?? email}
                    <button type="button" className="ac-filter-off" aria-label={t("admin.audiences.takeOff", { name: names[email] ?? email })}
                      onClick={() => set({ accountInfo: { emails: emails.filter((each) => each !== email) } })}><Icon name="close" size={14} /></button>
                  </span>
                ))}
              </div>
            </>
          )}
          {query.method === "ORG_UNIT" && <UnitPicker data={data} value={query.orgUnitInfo?.orgUnitId ?? ""} onChange={(orgUnitId) => set({ orgUnitInfo: { orgUnitId } })} label={t("vault.scope.unit")} />}
          {query.method === "SHARED_DRIVE" && (
            <div className="ac-checks">
              {data.drives.map((drive) => (
                <label key={drive.id} className="ac-choice">
                  <input type="checkbox" checked={drives.includes(drive.id)}
                    onChange={(event) => set({ sharedDriveInfo: { sharedDriveIds: event.target.checked ? [...drives, drive.id] : drives.filter((id) => id !== drive.id) } })} />{drive.name}
                </label>
              ))}
            </div>
          )}
          {query.method !== "SHARED_DRIVE" && (
            <label className="ac-choice">
              <input type="checkbox" checked={query.driveOptions?.sharedDrivesOption === "INCLUDED"} onChange={(event) => options({ sharedDrivesOption: event.target.checked ? "INCLUDED" : "NOT_INCLUDED" })} />{t("vault.withDrives")}
            </label>
          )}
        </div>
        <label className="vault-terms">{t("vault.terms")}<input value={query.terms ?? ""} placeholder={t("vault.termsHint")} onChange={(event) => set({ terms: event.target.value })} /></label>
        <label>{t("vault.changedFrom")}<input type="date" value={dayOf(query.startTime)} onChange={(event) => set({ startTime: startOf(event.target.value) })} /></label>
        <label>{t("vault.changedTo")}<input type="date" value={until} onChange={(event) => (setUntil(event.target.value), set({ endTime: startOf(event.target.value, 1) }))} /></label>
        <label>{t("vault.versionDate")}<input type="date" value={dayOf(query.driveOptions?.versionDate)} onChange={(event) => options({ versionDate: startOf(event.target.value) })} /></label>
        <div className="vault-acts">
          <button className="text-button primary" disabled={!whole || busy}>{t("vault.run")}</button>
          <button type="button" className="text-button" onClick={() => (setQuery(fresh), setUntil(""), setFound(null), setWrong(null))}>{t("vault.clear")}</button>
        </div>
        {wrong?.asks === asksOf(query) && <p className="ac-refused" role="alert">{whyOf(wrong.error)}</p>}
      </form>
      {found && (
        <>
          <p className="ac-results">
            <span>{found.count === undefined ? t("vault.foundShown", { count: found.files.length }) : t("vault.foundCount", { count: Number(found.count) })}</span>
            <button className="ac-link" disabled={!found.files.length} onClick={() => setNaming("export")}>{t("vault.export")}</button>
            <button className="ac-link" onClick={() => setNaming("save")}>{t("vault.saveSearch")}</button>
          </p>
          {found.without?.length ? <p className="ac-note" data-vault-left-out>{t("vault.leftOut", { apps: listed(found.without) })}</p> : null}
          <div className="ac-wide">
            <table className="ac-table">
              <thead>
                <tr>
                  <th>{t("admin.driveLog.name")}</th><th>{t("admin.driveLog.type")}</th><th>{t("admin.driveLog.owner")}</th><th>{t("vault.changed")}</th><th>{t("dlp.alert.status")}</th><th>{t("vault.kept")}</th>
                  <th className="number">{t("vault.size")}</th><th />
                </tr>
              </thead>
              <tbody>
                {found.files.length === 0 && <tr><td colSpan={8} className="muted">{t("vault.nothing")}</td></tr>}
                {found.files.map((file) => (
                  <tr key={file.id} className={file.state === "DELETED" ? "muted" : ""}>
                    <td className="vault-name" title={file.name}>{file.name}</td><td>{kindName(kindOf(file.mimeType))}</td><td className="vault-owner" title={file.sharedDrive || file.owner}>{file.sharedDrive || file.owner}</td>
                    <td>{formatWhen(file.modifiedTime)}</td><td>{t(states[file.state])}</td>
                    <td>{file.held ? t("vault.onHold") : file.retainedUntil ? (file.retainedUntil.startsWith("9999") ? t("vault.forever") : t("vault.keptUntil", { date: formatWhen(file.retainedUntil) })) : ""}</td>
                    <td className="number">{shownBytes(Number(file.size))}</td>
                    <td className="ac-row-acts"><button className="icon-button small" aria-label={t("vault.lookAt", { name: fileNameInLine(file.name) })} onClick={() => void look(file)}><Icon name="download" size={18} /></button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {found.next && <p className="ac-results"><button className="ac-link" disabled={busy} onClick={() => void run(found.query, found.next)}>{t("vault.more")}</button></p>}
        </>
      )}
      {naming && found && (
        <NameDialog title={t(naming === "save" ? "vault.saveSearch" : "vault.export")} close={() => setNaming(null)} keep={(name) => {
          const work = naming === "save" ? vaultApi.saveQuery(matter.matterId, name, found.query) : vaultApi.export(matter.matterId, name, found.query);
          setNaming(null);
          void work.then(() => (notify(t(naming === "save" ? "vault.searchSaved" : "vault.exportMade")), naming === "save" ? load() : exported()), failed(notify, refused));
        }} />
      )}
    </div>
  );
}

function NameDialog({ title, close, keep }: { title: string; close: () => void; keep: (name: string) => void }) {
  const [name, setName] = useState("");
  return (
    <Dialog title={title} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!name.trim()} onClick={() => keep(name)}>{title}</button>
      </>
    }>
      <div className="ac-form"><label>{t("admin.thingName")}<input autoFocus value={name} maxLength={100} onChange={(event) => setName(event.target.value)} /></label></div>
    </Dialog>
  );
}
