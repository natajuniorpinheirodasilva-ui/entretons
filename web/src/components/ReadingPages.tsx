import { ChevronLeft, ChevronRight } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { Chapter } from "@/lib/chapters";
import { arrangeColumns, chapterFlow, Columns, sheetFlow, type Cue } from "@/lib/flow";
import type { Place } from "@/lib/library";
import { paperStyle, sheetSize, type Format } from "@/lib/paper";
import { FACES, type Settings } from "@/lib/readingSettings";
import type { Scene } from "@/lib/scenes";

type Props = {
  chapters: Chapter[];
  scenes: Scene[];
  start: Place; // read only once: a new key goes somewhere else
  settings: Settings;
  format: Format | null;
  original: boolean; // pages as in the format, instead of adapted to the screen
  keys: boolean; // whether the keyboard turns pages
  onPlace: (place: Place, progress: number) => void;
  onEffects: (cues: Cue[]) => void; // the sound effects on the screen
  onEffect: (cue: Cue) => void; // one was clicked
};

const GAP = 80; // between two columns, so the neighbour never shows
const COMFORTABLE = 18; // size of the letters of an original page, in pixels, if there is room
const LINE_LETTERS = 33; // widest line, in font sizes: about 65 letters

const letters = (chapter: Chapter) => chapter.pages.reduce((n, { page }) => n + page.text.length, 0);
const chapterOf = (chapters: Chapter[], id: number) =>
  Math.max(0, chapters.findIndex((c) => c.pages.some(({ page }) => page.id === id)));

// How much of the book is read at the end of a screen, from 0 to 1.
function progressAt(chapters: Chapter[], index: number, column: number, count: number) {
  const total = chapters.reduce((n, c) => n + letters(c), 0);
  const before = chapters.slice(0, index).reduce((n, c) => n + letters(c), 0);
  return (before + (letters(chapters[index]) * (column + 1)) / count) / total;
}

// One screen of text at a time. The chapter is laid out in columns as tall as the screen, side by
// side, and turning the page slides to the next column.
export default function ReadingPages({ chapters, scenes, start, settings, format, original, keys, onPlace, onEffects, onEffect }: Props) {
  const stage = useRef<HTMLDivElement>(null);
  const text = useRef<HTMLElement>(null);
  const columns = useRef<Columns | null>(null);
  const goal = useRef<Place | number | "end">(start); // where to be after the next layout
  const [index, setIndex] = useState(() => chapterOf(chapters, start.page));
  const [view, setView] = useState({ column: 0, count: 1, slide: false });
  const [room, setRoom] = useState({ width: 0, height: 0 });
  const [fonts, setFonts] = useState(0); // counts the fonts that arrived after the text

  const chapter = chapters[index];
  // The lists are rebuilt on every render, but the book does not change while it is read.
  const html = useMemo(
    () =>
      original && format!.fixed
        ? sheetFlow(chapter)
        : chapterFlow(chapter, (page) => scenes.findIndex((s) => s.pages.some((p) => p.page.id === page.id)), original || !format),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [index, original],
  );

  const { size, spacing, face, justify, zoom, whole } = settings;
  const line = Math.round(size * spacing);
  const paper = useMemo(() => (original && format ? { ...sheetSize(format), style: paperStyle(format) } : null), [original, format]);
  const width = paper ? paper.textWidth : Math.floor(Math.min(room.width, size * LINE_LETTERS));
  const height = paper ? paper.textHeight : Math.floor(room.height / line) * line;
  const step = width + GAP;
  let scale = 1;
  if (paper && room.width > 0) {
    const fit = Math.min(room.width / paper.width, room.height / paper.height);
    scale = whole ? fit : zoom * Math.min(room.width / paper.width, Math.max(fit, COMFORTABLE / paper.letter));
  }

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setRoom({ width: entry.contentRect.width, height: entry.contentRect.height }));
    observer.observe(stage.current!);
    const onFonts = () => setFonts((n) => n + 1);
    document.fonts.addEventListener("loadingdone", onFonts);
    return () => {
      observer.disconnect();
      document.fonts.removeEventListener("loadingdone", onFonts);
    };
  }, []);

  // Reports the place, given the screen and the letter being read there.
  const report = useCallback(
    (column: number, count: number, at: number) => {
      const all = columns.current!;
      onEffects(all.cuesOn(column, count));
      let mark = all.marks[0];
      for (const m of all.marks) if (all.columnAt(m.at) <= column) mark = m;
      if (mark) onPlace({ page: mark.page, offset: at - mark.at }, progressAt(chapters, index, column, count));
    },
    // The lists are rebuilt on every render, but the book does not change while it is read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [onPlace, onEffects, index],
  );

  // Lays the chapter out again when anything about its shape changes.
  useLayoutEffect(() => {
    if (width <= 0 || height <= 0) return;
    arrangeColumns(text.current!, height, scale);
    const all = new Columns(text.current!, step * scale);
    columns.current = all;
    const count = Math.max(1, Math.round((text.current!.scrollWidth + GAP) / step));
    let to = goal.current;
    if (to === "end") to = all.startOf(count - 1);
    if (typeof to === "object") {
      const { page, offset } = to;
      to = Math.max(0, (all.marks.find((m) => m.page === page)?.at ?? 0) + offset);
    }
    // Kept until the page is turned: taking the start of each new screen instead would walk
    // backwards a little with every change of size.
    goal.current = to;
    const column = to === 0 ? 0 : Math.min(all.columnAt(to), count - 1);
    setView({ column, count, slide: false });
    report(column, count, to);
  }, [html, original, width, height, step, scale, line, size, face, justify, fonts, report]);

  const canGo = (by: 1 | -1) => (by > 0 ? view.column < view.count - 1 || index < chapters.length - 1 : view.column > 0 || index > 0);
  const turn = (by: 1 | -1) => {
    if (!canGo(by)) return;
    // A sheet taller than the screen starts to be read from its top.
    stage.current!.scrollTo({ top: by > 0 ? 0 : stage.current!.scrollHeight, behavior: "instant" });
    const column = view.column + by;
    if (column >= 0 && column < view.count) {
      const at = column === 0 ? 0 : columns.current!.startOf(column);
      goal.current = at;
      setView({ ...view, column, slide: true });
      report(column, view.count, at);
    } else {
      goal.current = by > 0 ? 0 : "end";
      setIndex(index + by);
    }
  };

  // Whether part of the sheet is below, or above, the screen.
  const hasMore = (by: 1 | -1) => {
    const { scrollTop, scrollHeight, clientHeight } = stage.current!;
    return by > 0 ? scrollTop + clientHeight < scrollHeight - 2 : scrollTop > 2;
  };

  useEffect(() => {
    if (!keys) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      const target = e.target as HTMLElement;
      if (target.closest("input")) return;
      if (e.key === " " && target.closest("button, [role=button]")) return;
      const by = { ArrowRight: 1, PageDown: 1, ArrowDown: 1, " ": e.shiftKey ? -1 : 1, ArrowLeft: -1, PageUp: -1, ArrowUp: -1 }[e.key];
      if (!by) return;
      e.preventDefault();
      if (!/Left|Right/.test(e.key) && hasMore(by as 1 | -1)) {
        stage.current!.scrollBy({ top: by * (e.key.startsWith("Arrow") ? 90 : stage.current!.clientHeight * 0.85), behavior: "smooth" });
        return;
      }
      turn(by as 1 | -1);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  });

  // A trackpad sends many small wheel events for one gesture: it counts as one turn.
  const turning = useRef<HTMLDivElement>(null);
  const wheel = useRef({ last: 0, turned: false });
  const onWheel = (e: WheelEvent) => {
    if (e.ctrlKey) return;
    const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
    const fresh = e.timeStamp - wheel.current.last > 120;
    wheel.current.last = e.timeStamp;
    if (fresh) wheel.current.turned = false;
    // The rest of a gesture that turned the page must not scroll the new one.
    if (wheel.current.turned) e.preventDefault();
    else if (fresh && Math.abs(delta) > 3 && !hasMore(delta > 0 ? 1 : -1)) {
      e.preventDefault();
      wheel.current.turned = true;
      turn(delta > 0 ? 1 : -1);
    }
  };
  // React does not let its own wheel events be prevented.
  const latestOnWheel = useRef(onWheel);
  useEffect(() => {
    latestOnWheel.current = onWheel;
  });
  useEffect(() => {
    const target = turning.current!;
    const listen = (e: WheelEvent) => latestOnWheel.current(e);
    target.addEventListener("wheel", listen, { passive: false });
    return () => target.removeEventListener("wheel", listen);
  }, []);

  const effectAt = (e: React.SyntheticEvent) => columns.current?.cueAt(e.target as Element);
  const onClick = (e: React.MouseEvent) => {
    const cue = effectAt(e);
    if (cue) onEffect(cue);
  };
  const onEffectKey = (e: React.KeyboardEvent) => {
    const cue = (e.key === "Enter" || e.key === " ") && !e.repeat && effectAt(e);
    if (!cue) return;
    e.preventDefault();
    onEffect(cue);
  };

  // Touch: swipe, or tap a side of the screen.
  const touch = useRef<{ x: number; y: number; time: number } | null>(null);
  const onPointerDown = (e: React.PointerEvent) => {
    touch.current = e.pointerType !== "mouse" && e.isPrimary ? { x: e.clientX, y: e.clientY, time: e.timeStamp } : null;
  };
  const onPointerUp = (e: React.PointerEvent) => {
    const from = touch.current;
    touch.current = null;
    if (!from || !e.isPrimary) return;
    const dx = e.clientX - from.x;
    const dy = e.clientY - from.y;
    if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy)) turn(dx < 0 ? 1 : -1);
    else if (Math.hypot(dx, dy) < 10 && e.timeStamp - from.time < 300 && !effectAt(e)) turn(e.clientX < window.innerWidth * 0.3 ? -1 : 1);
  };

  const progress = progressAt(chapters, index, view.column, view.count);
  const left = view.count - 1 - view.column;
  const unit = chapters.length > 1 ? "capítulo" : "livro";

  const look = paper
    ? {}
    : { fontFamily: `${FACES.find((f) => f.value === face)!.family}, serif`, fontSize: size, lineHeight: `${line}px`, "--line-height": `${line}px` };
  const content = (
    <div className="window" style={{ width, height }}>
      <article
        key={`${index} ${original}`}
        ref={text}
        className="prose flow"
        data-justify={(!paper && justify) || undefined}
        data-slide={view.slide || undefined}
        style={{ ...look, width, height, columnWidth: width - 0.5, columnGap: GAP, transform: `translateX(${-view.column * step}px)` } as React.CSSProperties}
        dangerouslySetInnerHTML={{ __html: html }}
      />
    </div>
  );

  return (
    <>
      <div ref={turning} className="turning" onPointerDown={onPointerDown} onPointerUp={onPointerUp} onClick={onClick} onKeyDown={onEffectKey}>
        <button className="turn" aria-label="Página anterior" disabled={!canGo(-1)} onClick={() => turn(-1)}>
          <ChevronLeft size={28} strokeWidth={1.6} />
        </button>
        <div ref={stage} className="stage" data-paper={!!paper || undefined}>
          {paper ? (
            <div style={{ width: paper.width * scale, height: paper.height * scale }}>
              <div className="book-sheet on-paper" style={{ ...paper.style, transform: `scale(${scale})` }}>
                {content}
              </div>
            </div>
          ) : (
            content
          )}
        </div>
        <button className="turn" aria-label="Próxima página" disabled={!canGo(1)} onClick={() => turn(1)}>
          <ChevronRight size={28} strokeWidth={1.6} />
        </button>
      </div>
      <footer className="reader-foot">
        <span>{left === 0 ? `Última página do ${unit}` : left === 1 ? `Falta 1 página no ${unit}` : `Faltam ${left} páginas no ${unit}`}</span>
        <span>{Math.min(100, Math.round(progress * 100))}%</span>
        <div className="progress" style={{ transform: `scaleX(${progress})` }} />
      </footer>
    </>
  );
}
