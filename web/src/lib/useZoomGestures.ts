import { useEffect, useRef } from "react";

const PINCH = 12; // what a trackpad has to move for one step

// Ctrl with the wheel, + or -, and pinching a trackpad: 1 to get bigger, -1 smaller, 0 back to normal. Without
// this the browser would enlarge the whole app, menus included, until it did not fit. `y` is where the pointer is.
export function useZoomGestures(onZoom: (by: -1 | 0 | 1, y?: number) => void) {
  const latest = useRef(onZoom);
  useEffect(() => {
    latest.current = onZoom;
  });
  useEffect(() => {
    let moved = 0;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      // A notch of a mouse wheel is one step, whatever its size; a trackpad sends many small moves.
      moved = e.deltaMode || Math.abs(e.deltaY) >= 50 ? Math.sign(e.deltaY) * PINCH : moved + e.deltaY;
      if (Math.abs(moved) < PINCH) return;
      latest.current(moved < 0 ? 1 : -1, e.clientY);
      moved = 0;
    };
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
      const by = ({ "+": 1, "=": 1, "-": -1, _: -1, "0": 0 } as const)[e.key];
      if (by === undefined) return;
      e.preventDefault();
      latest.current(by);
    };
    window.addEventListener("wheel", onWheel, { passive: false });
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("wheel", onWheel);
      window.removeEventListener("keydown", onKey);
    };
  }, []);
}
