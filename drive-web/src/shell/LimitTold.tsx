// The first time the drive is open with a storage limit set by an administrator,
// the place at the left that shows it says so, until the person has read it; a
// limit taken off and set again is told again.
import { useEffect, useState } from "react";
import { t } from "../i18n";
import { Balloon } from "./Balloon";

const KEY = "leafen:drive:storage-limit-told";

export function LimitTold({ limited }: { limited: boolean }) {
  const [told, setTold] = useState(() => localStorage.getItem(KEY) !== null);
  useEffect(() => {
    if (limited) return;
    localStorage.removeItem(KEY);
    setTold(false);
  }, [limited]);
  if (!limited || told) return null;
  return (
    <Balloon to='[data-place="storage"]' side="beside">
      <span>{t("storage.limitOn")}</span>
      <button onClick={() => (localStorage.setItem(KEY, "1"), setTold(true))}>{t("dialog.ok")}</button>
    </Balloon>
  );
}
