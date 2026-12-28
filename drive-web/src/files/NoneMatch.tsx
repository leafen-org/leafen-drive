// What a list narrowed by its chips says when nothing in it matches: that, and
// not that the place holds nothing. The same filters look over the whole drive
// from there.
import { useDrive } from "../state";
import { t } from "../i18n";
import { comeToNext } from "./listKeyboard";
import { searchFor } from "./searchFor";
import { writeSearch, type Search } from "./searchQuery";

/** `clear`: in an app's place, whose files no search of the drive finds, the filters are let go of instead. */
export function NoneMatch({ chips, clear }: { chips: Search; clear?: () => void }) {
  const { about } = useDrive();
  return (
    <>
      <h2>{t("empty.filtered.title")}</h2>
      {!clear && <p>{t("empty.filtered.body")}</p>}
      <button className="pill-button primary empty-narrow" onClick={() => (clear ? (comeToNext(), clear()) : searchFor(writeSearch(chips, about.rootFolderId)))}>
        {t(clear ? "chip.clearActive" : "empty.filtered.search")}
      </button>
    </>
  );
}
