// The field a comment or a reply is written in: @ names someone, whom the
// comment can then be given to as a task; ⌘Enter sends it. A reply's field
// stays for the next: its words leave it as they go, so what is typed
// straight after is the next reply's, and words that didn't go come back to
// it. One that closes once its words are kept (a new comment, an edit) holds
// them as they were till then. Its words are held outside it too, so that they
// are there when it comes back with its file (written.ts).
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { fieldEnter, imeComposing } from "@leafen/shared-web/fieldKeyBoundary";
import { offeredFor, type FoundFor } from "@leafen/shared-web/foundFor";
import { soNamedFirst } from "@leafen/shared-web/soNamed";
import { giveWordsBack, wordsBack } from "@leafen/shared-web/wordsBack";
import { api, type Person } from "../api";
import { initials } from "../format";
import { t } from "../i18n";
import { namedIn } from "./comments";
import type { Held } from "./written";

export function CommentField({ held, initial = "", placeholder, action, focus = false, tasks = true, stays = false, onSend, onCancel }: {
  held: Held; initial?: string; placeholder: string; action: string; /** With the keyboard as it comes: "always", with words held in it too. */ focus?: boolean | "always"; tasks?: boolean; /** It stays for the next words once these are sent. */ stays?: boolean;
  onSend: (text: string, assignee: string | null) => Promise<boolean>; onCancel: () => void;
}) {
  const [text, setText] = useState(() => held.read()?.text ?? initial);
  const [open, setOpen] = useState(focus || text !== "");
  const [found, setFound] = useState<FoundFor<Person> | null>(null);
  const [picked, setAt] = useState(0);
  const [given, setGiven] = useState(() => held.read()?.given ?? false);
  const [busy, setBusy] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const shown = useRef(true);
  useEffect(() => {
    shown.current = true;
    return () => void (shown.current = false);
  }, []);
  useEffect(() => held.hold(text.trim() && text !== initial ? { text, given } : null), [text, given]);
  useLayoutEffect(() => {
    const area = field.current;
    if (!area) return;
    area.style.height = "auto";
    area.style.height = `${area.scrollHeight + 2}px`;
  }, [text]);
  // Come back to with its words, it leaves the keyboard where it is.
  const [begun] = useState(() => focus === "always" || (focus && !held.read()));
  useEffect(() => {
    if (!begun) return;
    const area = field.current;
    area?.focus({ preventScroll: true });
    area?.setSelectionRange(area.value.length, area.value.length);
  }, [begun]);
  // The name being written after an @ at the caret.
  const naming = () => {
    const area = field.current;
    const before = area ? area.value.slice(0, area.selectionStart) : "";
    return /(?:^|[\s(,;])@([^\s@]*)$/.exec(before)?.[1];
  };
  const people = offeredFor(found, naming() ?? "", (person) => [person.displayName, person.emailAddress]) ?? [];
  const at = Math.min(picked, Math.max(0, people.length - 1));
  useEffect(() => {
    const name = naming();
    if (name === undefined) return setFound(null);
    let live = true;
    const timer = window.setTimeout(() => {
      api.people(name).then((answer) => {
        if (!live) return;
        const people = answer.people.filter((person) => person.emailAddress);
        setFound({ words: name, all: soNamedFirst(people, name, (person) => [person.displayName, person.emailAddress]) });
        setAt(0);
      }, () => live && setFound(null));
    }, 120);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [text]);
  const named = namedIn(text);
  const pick = (person: Person) => {
    const area = field.current;
    if (!area) return;
    const caret = area.selectionStart;
    const start = area.value.slice(0, caret).lastIndexOf("@");
    const next = `${area.value.slice(0, start)}@${person.emailAddress} ${area.value.slice(caret)}`;
    setText(next);
    setFound(null);
    window.requestAnimationFrame(() => {
      area.focus();
      const to = start + person.emailAddress.length + 2;
      area.setSelectionRange(to, to);
    });
  };
  const send = async () => {
    const words = text.trim();
    if (!words || (busy && !stays)) return;
    const assignee = given && named.length ? named[0] : null;
    if (stays) {
      const going = onSend(words, assignee);
      setText("");
      setGiven(false);
      if (!(await going)) {
        if (!shown.current) return held.hold({ text: wordsBack(words, held.read()?.text ?? ""), given: assignee !== null });
        giveWordsBack(words, setText);
        if (assignee) setGiven(true);
      } else if (!field.current?.value.trim()) setOpen(false);
      return;
    }
    setBusy(true);
    const done = await onSend(words, assignee);
    setBusy(false);
    if (done) {
      held.hold(null);
      setText("");
      setOpen(false);
      setGiven(false);
    }
  };
  const cancel = () => {
    held.hold(null);
    setText("");
    setOpen(false);
    onCancel();
  };
  return (
    <div className="pv-field">
      <div className="pv-field-box">
        <textarea
          ref={field}
          rows={1}
          value={text}
          readOnly={busy && !stays}
          placeholder={placeholder}
          aria-label={placeholder}
          aria-expanded={people.length > 0}
          aria-autocomplete="list"
          onFocus={() => setOpen(true)}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            event.stopPropagation();
            // The keys that put a letter together are the letter's: its Escape lets go of the letter, not of what is written.
            if (imeComposing(event)) return;
            if (people.length) {
              if (event.key === "ArrowDown" || event.key === "ArrowUp") {
                event.preventDefault();
                return setAt((at + (event.key === "ArrowDown" ? 1 : people.length - 1)) % people.length);
              }
              if (fieldEnter(event) || event.key === "Tab") {
                event.preventDefault();
                return pick(people[at]);
              }
              if (event.key === "Escape") return setFound(null);
            }
            if (fieldEnter(event) && (event.metaKey || event.ctrlKey)) {
              event.preventDefault();
              void send();
            } else if (event.key === "Escape") {
              // What is written stays: only its Cancel lets go of it.
              if (text.trim() && text !== initial) event.currentTarget.blur();
              else cancel();
            }
          }}
        />
        {people.length > 0 && (
          <div className="pv-people" role="listbox">
            {people.map((person, index) => (
              <div key={person.permissionId} role="option" aria-selected={index === at} onMouseMove={() => setAt(index)} onMouseDown={(event) => (event.preventDefault(), pick(person))}>
                <span className="avatar">{initials(person.displayName || person.emailAddress)}</span>
                <span>
                  <b>{person.displayName || person.emailAddress}</b>
                  <small>{person.emailAddress}</small>
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
      {tasks && named.length > 0 && (
        <label className="pv-give">
          <input type="checkbox" checked={given} onChange={(event) => setGiven(event.target.checked)} />
          {t("comment.assignTo", { who: named[0] })}
        </label>
      )}
      <p className="pv-field-note">{t("comment.seenByViewers")}</p>
      {named.length > 0 && <p className="pv-field-note">{t("comment.mentionNote")}</p>}
      {open && (
        <div className="pv-field-actions">
          <button className="text-button" onClick={cancel}>
            {t("dialog.cancel")}
          </button>
          <button className="pill-button primary" disabled={!text.trim() || (busy && !stays)} onClick={() => void send()}>
            {action}
          </button>
        </div>
      )}
    </div>
  );
}
