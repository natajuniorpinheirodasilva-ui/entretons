import type { Editor } from "@tiptap/react";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Page } from "./api";
import { titleInText } from "./chapters";
import { findCut, goToEnd, goToStart, isBlank, joinPages, overBy, pullUp, pushDown } from "./pageBreak";

export type Edge = "join" | "up" | "down"; // the cursor leaves the page by its start or its end

type Options = {
  pages: Page[];
  fixed: boolean; // the pages are those of an imported file
  onCreate: (after: Page, before: number) => Promise<Page>;
  onDiscard: (id: number) => void; // a page left with nothing
};

// Text goes on in the next page only if that one does not start something of its own.
function takes(next: Page | undefined, from: Page, editor: Editor | undefined) {
  if (!next || next.audioFile || next.songEnds || next.chapter || next.silent !== from.silent) return false;
  // What was just written is only in the editor.
  const html = editor?.getHTML() ?? next.html;
  const text = editor?.getText({ blockSeparator: "\n\n" }) ?? next.text;
  return !/^(<p[^>]*><\/p>)*<h[23]/.test(html) && !titleInText(text);
}

// Keeps each page within its sheet while it is written, as a word processor does. Pages are only
// touched after a change in them or in the one before: opening a book moves nothing.
export function usePageFlow(options: Options) {
  const latest = useRef(options);
  const creating = useRef<number | "asked" | null>(null); // a page on its way, until it is in the book: only one at a time
  useEffect(() => {
    latest.current = options;
    if (options.pages.some((p) => p.id === creating.current)) creating.current = null;
  });
  const editors = useRef(new Map<number, Editor>());
  const extra = useRef(new Map<number, number>()); // see overBy
  const waiting = useRef(new Map<number, number>()); // page to be ready: the one that needs it
  const queued = useRef(new Set<number>());
  const justCut = useRef(new Set<number>());
  const emptied = useRef(new Set<number>());
  const [awake, setAwake] = useState<ReadonlySet<number>>(new Set()); // pages far from the screen that need an editor

  const check = useCallback((id: number) => {
    const settle = async () => {
      queued.current.delete(id);
      const editor = editors.current.get(id);
      const { pages, onCreate, onDiscard } = latest.current;
      const at = pages.findIndex((p) => p.id === id);
      if (!editor || editor.isDestroyed || at < 0) return;
      if (editor.view.composing) return void setTimeout(settle, 200); // an accent half typed
      const page = pages[at];
      const next = pages[at + 1] as Page | undefined;
      const below = next && editors.current.get(next.id);
      const whenReady = (other: number) => {
        waiting.current.set(other, id);
        setAwake((all) => (all.has(other) ? all : new Set(all).add(other)));
      };

      const cut = findCut(editor, extra.current.get(id));
      if (cut !== null) {
        if (!takes(next, page, below)) {
          if (creating.current) return void setTimeout(settle, 100);
          creating.current = "asked";
          try {
            const made = await onCreate(page, next?.id ?? 0);
            creating.current = latest.current.pages.some((p) => p.id === made.id) ? null : made.id;
            whenReady(made.id);
          } catch {
            creating.current = null; // said on the screen: the page stays long until the next change
          }
        } else if (below) {
          justCut.current.add(id);
          emptied.current.delete(next!.id);
          pushDown(editor, below, cut);
        } else whenReady(next!.id);
        return;
      }
      // Without this, letters of many sizes could go up and down for ever.
      if (justCut.current.delete(id) || !next || !takes(next, page, below)) return;
      if (!below) {
        if (/^<p[^>]*data-continues/.test(next.html)) whenReady(next.id);
      } else if (pullUp(editor, below)) emptied.current.add(next.id);
      else if (emptied.current.delete(next.id) && isBlank(below.state.doc) && !next.songLast && !below.view.hasFocus()) onDiscard(next.id);
    };
    if (queued.current.has(id)) return;
    queued.current.add(id);
    queueMicrotask(settle); // before the next key
  }, []);

  const onLive = useCallback(
    (id: number, editor: Editor | null) => {
      if (!editor) {
        editors.current.delete(id);
        extra.current.delete(id);
        return;
      }
      editors.current.set(id, editor);
      document.fonts.ready.then(() => {
        if (editor.isDestroyed) return;
        if (latest.current.fixed) extra.current.set(id, overBy(editor));
        const needs = waiting.current.get(id);
        waiting.current.delete(id);
        if (needs) check(needs);
      });
    },
    [check],
  );

  const onEdge = useCallback(
    (id: number, edge: Edge) => {
      const { pages, onDiscard } = latest.current;
      const at = pages.findIndex((p) => p.id === id);
      const editor = editors.current.get(id);
      const other = editors.current.get(pages[at + (edge === "down" ? 1 : -1)]?.id);
      if (!editor || !other) return false;
      if (edge !== "join") {
        (edge === "down" ? goToStart : goToEnd)(other);
        return true;
      }
      const page = pages[at];
      if (isBlank(editor.state.doc)) {
        goToEnd(other);
        if (!page.audioFile && !page.chapter && !page.silent && !page.songEnds && !page.songLast) onDiscard(id);
      } else if (takes(page, pages[at - 1], editor)) {
        joinPages(other, editor);
        check(pages[at - 1].id);
      } else goToEnd(other);
      return true;
    },
    [check],
  );

  const isWriting = useCallback((id: number) => !!editors.current.get(id)?.view.hasFocus(), []);

  return { awake, check, onLive, onEdge, isWriting };
}
