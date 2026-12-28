// The tab's title: the place shown, then the service ("내 드라이브 -
// 드라이브"), in the words the screens speak (shared-web tabName.ts). A view
// that knows its place names it; undefined leaves the title
// to a view below that knows better (a folder's name).
import { useEffect } from "react";
import { nameTab } from "@leafen/shared-web/tabName";
import { t } from "../i18n";

/** Names the tab after a place, or a file open alone in it. */
export const namePlaceTab = (place: string): void => nameTab(() => `${place} - ${t("app.name")}`);

export function useTabTitle(place: string | undefined): void {
  useEffect(() => {
    if (place !== undefined) namePlaceTab(place);
  }, [place]);
}

/** The tab's title where no place of the drive is shown: the service alone. */
export function useServiceTitle(): void {
  useEffect(() => nameTab(() => t("app.name")), []);
}
