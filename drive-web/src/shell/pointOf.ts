import type { MouseEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";

/** Where a menu a button asks for opens: at the pointer — `below` it by so much —, or under the button when a key pressed it. */
export function pointOf(event: MouseEvent, below = 0): { x: number; y: number } {
  if (event.detail > 0) return { x: event.clientX, y: event.clientY + below };
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  return { x: startOf(box), y: box.bottom + 4 };
}

/** Where the menu of a place's own name opens: right under the name, from its start, wherever on it the press was. */
export function underOf(event: MouseEvent): { x: number; y: number } {
  const box = event.currentTarget.getBoundingClientRect();
  return { x: startOf(box), y: box.bottom };
}
