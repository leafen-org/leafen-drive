// The search box labels are picked with, its list open under it: first the
// labels the person used lately, then all the others.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { nameHolds, partsSoNamedFirst } from "@leafen/shared-web/soNamed";
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import { usedLately, type Label } from "./labelsApi";
import { usePlaceUnder } from "./Picks";

/**
 * How it stands: `open` its list under it, both going as the keyboard leaves them; `folds` the list hangs over what is
 * below and Escape folds it alone, the box staying — typing, a click or the down arrow in the box opens it again;
 * `field` a field of a window among others, its name on its edge, the list over the window while the box has the keyboard.
 */
export function LabelPicker({ labels, title = "labels.canApply", onPick, onLeave, stands = "open", start = true }: {
  labels: Label[]; /** What those not used lately are headed by. */ title?: MessageKey; onPick: (label: Label) => void; onLeave?: () => void;
  stands?: "open" | "folds" | "field"; /** Whether it takes the keyboard as it comes, its list open. */ start?: boolean;
}) {
  const [text, setText] = useState("");
  // The label Enter picks: none until one is pointed at or gone to, or the list is narrowed.
  const [at, setAt] = useState(-1);
  const [open, setOpen] = useState(start);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const box = useRef<HTMLSpanElement>(null);
  const field = stands === "field";
  const folds = stands !== "open";
  const place = usePlaceUnder(() => box.current, open && field);
  const asked = text.trim().toLowerCase();
  const lately = usedLately(labels);
  const named = (some: Label[]) => some.filter((label) => nameHolds(label.properties.title, text));
  const groups = partsSoNamedFirst<MessageKey, Label>([["labels.suggested", named(lately)], [title, named(labels.filter((label) => !lately.includes(label)))]], text, (label) => label.properties.title)
    .map(([title, labels]) => ({ title, labels }));
  const found = groups.flatMap((group) => group.labels);
  useLayoutEffect(() => void (start && input.current?.focus()), [start]);
  useEffect(() => setAt(asked ? 0 : -1), [asked]);
  useEffect(() => {
    list.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" });
  }, [at]);
  const lines = open && (!field || place) && (
    <div className={`label-picker-list${field ? " over" : ""}`} role="listbox" aria-label={t("labels.search")} ref={list} style={field ? place : undefined} onMouseDown={(event) => event.preventDefault()}>
      {!found.length && <span className="label-picker-title">{t(field ? "labels.noneFound" : "labels.none")}</span>}
      {groups.map((group) => (
        <div key={group.title} role="group" aria-label={t(group.title)}>
          <span className="label-picker-title" aria-hidden>{t(group.title)}</span>
          {group.labels.map((label) => {
            const index = found.indexOf(label);
            return (
              <div key={label.id} role="option" aria-selected={index === at} className={`label-picker-option${index === at ? " on" : ""}`} onMouseMove={() => setAt(index)} onClick={() => onPick(label)}>
                <Icon name="tag" size={20} />
                <span className="label-title">{label.properties.title}</span>
              </div>
            );
          })}
        </div>
      ))}
    </div>
  );
  return (
    <div className={`label-picker${folds ? " folds" : ""}${field ? " field" : ""}`}
      onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && (field && setOpen(false), onLeave?.())}>
      <span className={`label-picker-box${text ? " filled" : ""}`} ref={box}>
        <Icon name="search" size={folds ? 24 : 20} />
        {field && <span className="label-picker-name" aria-hidden>{t("labels.search")}</span>}
        <input
          ref={input}
          role="combobox"
          aria-expanded={open}
          aria-label={t("labels.search")}
          placeholder={field ? undefined : t("labels.search")}
          value={text}
          onChange={(event) => (setText(event.target.value), setOpen(true))}
          onClick={() => setOpen(true)}
          onKeyDown={(event) => {
            // The keys that put a letter together are the letter's: the Enter that ends it comes again as itself, and would open the file behind.
            if (imeComposing(event)) return;
            const by = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
            if (!open && by) return event.preventDefault(), setOpen(true);
            if (by && found.length) (event.preventDefault(), setAt(at < 0 && by < 0 ? found.length - 1 : (at + by + found.length) % found.length));
            if (fieldEnter(event) && open && found[at]) (event.preventDefault(), onPick(found[at]));
            if (event.key === "Escape" && folds && open) (event.stopPropagation(), setOpen(false));
            else if (event.key === "Escape" && onLeave) (event.stopPropagation(), onLeave());
          }}
        />
      </span>
      {field ? lines && createPortal(lines, box.current?.closest(".scrim") ?? document.body) : lines}
    </div>
  );
}
