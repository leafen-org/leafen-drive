// Whom the advanced search asks for: a person or a group picked as the share
// window offers them, by a name or an address — or, nobody picked, the words
// typed, which the search takes as the name of whoever is so called.
import { useState } from "react";
import type { Sharer } from "../files/searchQuery";
import { t } from "../i18n";
import { calledSo, groupKey, useNames } from "../people";
import { chipOf, ofPerson, PeopleField, type Chip } from "../share/PeopleField";
import { useDrive } from "../state";

type Who = Sharer["who"];

export function AdvancedPerson({ label, who, groups = false, focus = false, onWho }: {
  /** Whom it opens on; what is picked or typed in it after is told by onWho, no one with undefined. */
  label: string; who?: Who; groups?: boolean; focus?: boolean; onWho: (who: Who | undefined) => void;
}) {
  const me = useDrive().about.user;
  const [begun] = useState(typeof who === "object" && calledSo(who.id) ? who.id : "");
  const [chip, setChip] = useState<Chip | null>(() => {
    if (who === "me") return ofPerson({ ...me, permissionId: me.permissionId ?? "" });
    if (typeof who !== "object" || !who.id || begun) return null;
    const group = who.id.startsWith("group:") ? who.id.slice("group:".length) : undefined;
    return chipOf(who.id) ?? { key: who.id, name: "", groupId: group, userId: group ? undefined : who.id, known: true };
  });
  const called = useNames(chip && !chip.name ? [chip.key] : []);
  const pick = (picked: Chip | undefined) => {
    setChip(picked ?? null);
    if (!picked) onWho(undefined);
    else if (picked.userId && picked.userId === me.permissionId) onWho("me");
    else onWho({ id: picked.groupId ? groupKey({ groupId: picked.groupId }) : (picked.address || picked.userId || "") });
  };
  return (
    <PeopleField className="advanced-person" label={label} hint={t("advanced.sharedToHint")} focus={focus} groups={groups} self typed most={1} begun={begun}
      chips={chip ? [chip.name ? chip : { ...chip, name: called(chip.key) }] : []} onChips={(chips) => pick(chips[0])}
      onText={(text) => {
        const words = text.replace(/"/g, "");
        if (!chip) onWho(words === "me" ? "me" : words ? { id: words } : undefined);
      }} />
  );
}
