// A list to pick one from: the browser's own list, with the triangle the
// drive's other fields have in place of the browser's arrow, which is another
// in each browser. `Pick` takes a list's own attributes, and stands as large as
// where it is has it; `OnePick` is a field of the drive's windows.
import type { ComponentProps, ReactNode } from "react";
import { Icon } from "./icons";

export function Pick({ className = "", drop = 20, ...list }: ComponentProps<"select"> & { /** The triangle's box. */ drop?: number }) {
  return (
    <span className={`list-pick ${className}`}>
      <select {...list} />
      <Icon name="drop" size={drop} />
    </span>
  );
}

/** In a label its words name it; `label` names one that stands alone. */
export function OnePick({ className = "", label, value, disabled, onChange, children }: {
  className?: string; label?: string; value: string | undefined; disabled?: boolean; onChange: (value: string) => void; children: ReactNode;
}) {
  return (
    <Pick className={`one-pick ${className}`} drop={24} aria-label={label} value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)}>
      {children}
    </Pick>
  );
}
