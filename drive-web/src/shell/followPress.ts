// A press followed as it moves, to where it is let go of. It is that finger, pen or button alone, whatever others do
// meanwhile. One taken away before it is let go of — the browser scrolls or zooms with it, the system takes the screen —
// ends nowhere, and leaves nothing listening for the next press. What is dragged by a finger says so in its style too
// (touch-action: none), or the browser takes every such press to scroll with.

/** Follows `press`: `moved` as it goes, then `ended` once, with where it was let go of, or none. What it answers ends it nowhere. */
export function followPress(press: { pointerId: number }, moved: (to: PointerEvent) => void, ended: (at: PointerEvent | null) => void): () => void {
  let going = true;
  const own = (event: PointerEvent) => event.pointerId === press.pointerId;
  const move = (event: PointerEvent) => own(event) && moved(event);
  const end = (at: PointerEvent | null) => {
    if (!going) return;
    going = false;
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    window.removeEventListener("pointercancel", taken);
    ended(at);
  };
  const up = (event: PointerEvent) => own(event) && end(event);
  const taken = (event: PointerEvent) => own(event) && end(null);
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
  window.addEventListener("pointercancel", taken);
  return () => end(null);
}
