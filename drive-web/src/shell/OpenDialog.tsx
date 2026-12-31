// The dialog that is open over a page, apart from it (shared-web boxFault.tsx):
// one that can't be drawn closes and is said so, the list, the preview or the
// words being written under it as they were. Whoever waits for its answer
// (`onAnswer`) has none then, as after Cancel.
import { isValidElement } from "react";
import { Apart } from "@leafen/shared-web/boxFault";
import { useDrive } from "../state";

export function OpenDialog() {
  const { dialog, closeDialog } = useDrive();
  if (!dialog) return null;
  const answered = isValidElement<{ onAnswer?: (answer: null) => void }>(dialog) ? dialog.props.onAnswer : undefined;
  return <Apart onClose={() => (closeDialog(), answered?.(null))}>{dialog}</Apart>;
}
