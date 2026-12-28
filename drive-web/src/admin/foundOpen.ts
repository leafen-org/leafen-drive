// Whether the list a search field of the console found is open. Its person
// opens it — by typing, by pressing the field, by going down into it — and it
// closes as they press Esc, choose from it or leave the field. What was found
// coming late, or read again after something is saved, opens nothing.
import { useEffect, useRef, useState, type FocusEvent } from "react";

/** The list's state, with what goes on the box that holds the field and its list, and on the list itself; `at` is which of its lines the arrows are at. */
export function useFoundOpen(at: number) {
  const [open, setOpen] = useState(false);
  const lines = useRef<HTMLElement | null>(null);
  // That line comes in sight, of a list longer than its room.
  useEffect(() => {
    lines.current?.querySelector(".current")?.scrollIntoView({ block: "nearest" });
  }, [at]);
  return {
    open, setOpen,
    box: { onBlur: (event: FocusEvent<HTMLElement>) => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false); } },
    // The keys stay in the field as a line is pressed: a browser that focuses no button would close the list first.
    list: { ref: (list: HTMLElement | null) => void (lines.current = list), onMouseDown: (event: { preventDefault: () => void }) => event.preventDefault() },
  };
}
