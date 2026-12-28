// To the list of what a search finds, whatever asks for it — the search box, the
// advanced search, a filter that matched nothing where it was —: the first found
// has the keyboard as the list comes, or at once where it is the list on the
// page already.
import { go } from "../router";
import { sendList } from "../shell/keys";
import { comeToNext } from "./listKeyboard";
import { searchAddress } from "./searchQuery";

export function searchFor(text: string): void {
  comeToNext();
  const next = searchAddress(text), again = next === window.location.pathname + window.location.search;
  go(next);
  if (again) sendList("back");
}
