// A dialog over the page: a title, its body, and its buttons; Escape and a
// click outside close it. The press that opened it, made twice, answers
// nothing in it (shared-web pressTwice.ts).
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Apart } from "@leafen/shared-web/boxFault";
import { fieldEnter, fieldEscape } from "@leafen/shared-web/fieldKeyBoundary";
import { noSecondPress } from "@leafen/shared-web/pressTwice";
import { t } from "../i18n";
import { useDrive, useDriveIfAny } from "../state";
import { useDialogKeyboard } from "./dialogKeyboard";

/** Its width and shape, by what it asks (styles-dialogs.css). */
type Wide = "options" | "search" | "prompt" | "picker" | "lock" | "named" | "versions" | "fit" | "approval" | "signers" | "asked" | "adopt" | "keys" | "driveName" | "toDrive" | "finding" | "rewind" | "risk" | "problems" | "stop";
type DialogProps = { title: ReactNode; children: ReactNode; actions?: ReactNode; wide?: boolean | Wide; onClose?: () => void;
  /** It opens on itself, not on the button that ends it: there is first something to read, or to do, in it. */ onItself?: boolean;
  /** It opens on the button that changes nothing: the other loses what is nowhere else. */ onStay?: boolean;
  /** All it asks is one choice: Enter on a choice answers with it. */ choice?: boolean };

/** Apart from the page: one that can't be drawn closes alone, as by Escape (shared-web boxFault.tsx). */
export function Dialog({ onClose, ...its }: DialogProps) {
  // One that closes itself is drawn where no drive is open too, as a file read with no sign-in.
  const drive = useDriveIfAny();
  const close = onClose ?? drive?.closeDialog ?? (() => undefined);
  return <Apart onClose={close}><OpenDialog {...its} close={close} /></Apart>;
}

function OpenDialog({ title, children, actions, wide = false, close, onItself = false, onStay = false, choice = false }: Omit<DialogProps, "onClose"> & { close: () => void }) {
  const [notTwice] = useState(noSecondPress);
  const keyboard = useDialogKeyboard(onItself ? "" : onStay ? ".dialog-actions .text-button" : undefined, choice ? ".dialog-actions .primary" : undefined);
  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      // The Escape that lets go of letters being put together is theirs.
      if (fieldEscape(event)) close();
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [close]);
  return (
    <div className="scrim" {...notTwice} onMouseDown={(event) => event.target === event.currentTarget && close()}>
      <div
        className={`dialog${wide ? (wide === true ? " dialog-wide" : ` dialog-${wide}`) : ""}`}
        {...keyboard}
      >
        <div className="dialog-title">{title}</div>
        <div className="dialog-body">{children}</div>
        {actions && <div className="dialog-actions">{actions}</div>}
      </div>
    </div>
  );
}

/** A dialog that asks for a name: a new folder, a rename, a workspace —, narrow for a new name and wide for a rename. */
export function PromptDialog({ title, initial, action, select = "all", wide = false, narrow = false, onSubmit }: {
  title: string; initial: string; action: string; select?: "all" | "stem"; wide?: boolean;
  /** The narrowest: 280 across, its field as wide as twenty letters — a new shared drive's. */ narrow?: boolean;
  /** Answers what follows once the dialog is closed, where something does. */
  onSubmit: (value: string) => Promise<void | (() => void)>;
}) {
  const { closeDialog, fail } = useDrive();
  const [value, setValue] = useState(initial);
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const field = input.current;
    if (!field) return;
    field.focus();
    const dot = initial.lastIndexOf(".");
    field.setSelectionRange(0, select === "stem" && dot > 0 ? dot : initial.length);
  }, [initial, select]);
  const submit = async () => {
    if (!value.trim() || busy) return;
    setBusy(true);
    try {
      const then = await onSubmit(value.trim());
      closeDialog();
      then?.();
    } catch (error) {
      fail(error);
      setBusy(false);
    }
  };
  return (
    <Dialog
      title={title}
      wide={wide ? "options" : narrow ? "named" : "prompt"}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button prompt-go" disabled={!value.trim() || busy} onClick={() => void submit()}>
            {action}
          </button>
        </>
      }
    >
      <input
        ref={input}
        className="text-field prompt-field"
        aria-label={title}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        onKeyDown={(event) => {
          if (fieldEnter(event)) void submit();
        }}
      />
    </Dialog>
  );
}
