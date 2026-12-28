// What is used of a storage that is limited: a bar as full as it is, and how
// much of how much, in words.
import { formatSize } from "../format";
import { t } from "../i18n";

/** The share of the limit from which storage is low. */
export const LOW_STORAGE = 0.9;

/** The bar alone. A sliver shows of whatever is used; past a limit lowered since, or of none given, it is full. */
export function StorageBar({ used, limit }: { used: number; limit: number }) {
  return (
    <div className={`storage-bar${used >= limit * LOW_STORAGE ? " near" : ""}`} aria-hidden>
      <span style={{ width: `${Math.min(100, Math.max(used ? 1 : 0, limit ? (used / limit) * 100 : 100))}%` }} />
    </div>
  );
}

/** A shared drive's in its facts: the bar over its words. */
export function StorageOf({ used, limit }: { used: number; limit: number }) {
  return (
    <span className="storage-of">
      <StorageBar used={used} limit={limit} />
      <span>{t("storage.of", { used: formatSize(used), limit: formatSize(limit) })}</span>
    </span>
  );
}
