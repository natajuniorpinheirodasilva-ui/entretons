import { useLayoutEffect, useRef, useState } from "react";
import { useZoomGestures } from "./useZoomGestures";

const KEY = "book:editor-zoom";
export const PAGE_ZOOM = { min: 0.5, max: 3 };

type Anchor = { sheet: Element; part: number; y: number; middle: number };

// The size of the pages while writing. `pages` is the element with the sheets, which are drawn from --zoom.
export function usePageZoom() {
  const pages = useRef<HTMLElement>(null);
  const anchor = useRef<Anchor | null>(null);
  const [zoom, setZoom] = useState(1);

  useLayoutEffect(() => {
    const saved = Number(localStorage.getItem(KEY));
    // Only known here: the page is first drawn without it.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (saved >= PAGE_ZOOM.min && saved <= PAGE_ZOOM.max) setZoom(saved);
  }, []);

  const change = (by: -1 | 0 | 1, pointer?: number) => {
    const next = by === 0 ? 1 : Math.min(PAGE_ZOOM.max, Math.max(PAGE_ZOOM.min, Math.round((zoom + by / 10) * 10) / 10));
    if (next === zoom) return;
    const main = pages.current!;
    // What is under the pointer, or being written, stays where it is.
    const y = pointer ?? caretTop(main) ?? window.innerHeight / 2;
    const sheets = [...main.querySelectorAll(".sheet")];
    const sheet = sheets.find((s) => s.getBoundingClientRect().bottom > y) ?? sheets.at(-1);
    if (sheet) {
      const { top, height } = sheet.getBoundingClientRect();
      anchor.current = { sheet, part: (y - top) / height, y, middle: (main.scrollLeft + main.clientWidth / 2) / main.scrollWidth };
    }
    localStorage.setItem(KEY, String(next));
    setZoom(next);
  };
  useZoomGestures(change);

  useLayoutEffect(() => {
    const main = pages.current!;
    const from = anchor.current;
    anchor.current = null;
    main.scrollLeft = (from?.middle ?? 0.5) * main.scrollWidth - main.clientWidth / 2;
    if (!from) return;
    const { top, height } = from.sheet.getBoundingClientRect();
    window.scrollBy({ top: top + from.part * height - from.y, behavior: "instant" });
  }, [zoom]);

  return { pages, zoom, change };
}

function caretTop(main: HTMLElement) {
  const selection = getSelection();
  if (!selection?.rangeCount || !main.contains(selection.focusNode)) return null;
  const { focusNode: node } = selection;
  const range = selection.getRangeAt(0);
  // An empty paragraph has no box for the caret, but has its own.
  const box = range.getClientRects()[0] ?? (node instanceof Element ? node : node!.parentElement!).getBoundingClientRect();
  return box.top > 0 && box.top < window.innerHeight ? box.top : null;
}
