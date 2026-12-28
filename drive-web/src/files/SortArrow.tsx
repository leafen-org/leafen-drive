// A column's name in a list's head, and beside it which way the list is ordered by it.
import type { ReactNode } from "react";
import { Icon } from "../icons";

/** A column's name on one line, cut short where the column is narrower; its head's tip says it whole then (shell/Tips.tsx). */
export function ColumnWords({ children }: { children: ReactNode }) {
  return <span className="column-words" data-tip-words>{children}</span>;
}

export function SortArrow({ descending }: { descending: boolean }) {
  return (
    <span className={`sort-arrow${descending ? " down" : ""}`} aria-hidden>
      <Icon name="back" size={18} />
    </span>
  );
}
