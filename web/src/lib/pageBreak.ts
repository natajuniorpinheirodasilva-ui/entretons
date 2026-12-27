import type { Editor } from "@tiptap/react";
import { Fragment, type Node } from "@tiptap/pm/model";
import { Selection } from "@tiptap/pm/state";

// Where the text of a page being written goes past the end of its sheet, and how it moves to the next.

const PX = 96 / 72; // pixels in a point
const PLAIN = { width: 680, height: 1020, side: "84px" }; // .sheet in globals.css, without a format
const SLACK = 1.5; // pixels, for rounding

type Sheet = { zoom: number; end: number; room: number }; // where the text must end on the screen, and the most it can take

// Measures the page as it is on paper, even if the window is too narrow to show it in its full width.
function onSheet<T>(editor: Editor, measure: (sheet: Sheet) => T): T | null {
  const sheet = editor.view.dom.closest<HTMLElement>(".sheet");
  if (!sheet) return null;
  const css = getComputedStyle(sheet);
  const points = (name: string) => parseFloat(css.getPropertyValue(name)) * PX || 0;
  const zoom = parseFloat(css.getPropertyValue("--zoom")) || 1;
  const width = points("--paper-width") || PLAIN.width;
  const height = points("--paper-height") || PLAIN.height;
  sheet.style.contentVisibility = "visible"; // far from the screen it has no layout
  if (Math.abs(sheet.getBoundingClientRect().width - width * zoom) > 1) {
    sheet.style.width = `${width}px`;
    if (!points("--paper-width")) sheet.style.paddingInline = PLAIN.side;
  }
  try {
    const folio = sheet.querySelector(".sheet-folio")!.getBoundingClientRect().height;
    const end = sheet.getBoundingClientRect().top + height * zoom - folio;
    return measure({ zoom, end, room: end - editor.view.dom.getBoundingClientRect().top });
  } finally {
    for (const name of ["content-visibility", "width", "padding-inline"]) sheet.style.removeProperty(name);
  }
}

const boxOf = (editor: Editor, pos: number) => (editor.view.nodeDOM(pos) as HTMLElement).getBoundingClientRect();
const lineHeight = (editor: Editor, block: number, zoom: number) =>
  parseFloat(getComputedStyle(editor.view.nodeDOM(block) as HTMLElement).lineHeight) * zoom;

// The first place in a paragraph that does not fit: null when all does, its start when nothing does.
// Only between words, since joining the two pieces again puts a space there.
function cutInside(editor: Editor, paragraph: Node, pos: number, end: number, zoom: number) {
  const height = lineHeight(editor, pos, zoom);
  const fits = (at: number, side: number) => {
    const { top, bottom } = editor.view.coordsAtPos(at, side);
    return (top + bottom + height) / 2 <= end + SLACK;
  };
  const start = pos + 1;
  let low = start;
  let high = start + paragraph.content.size;
  if (fits(high, -1)) return null;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (fits(middle, 1)) low = middle + 1;
    else high = middle;
  }
  const text = paragraph.textBetween(0, paragraph.content.size, undefined, "\n");
  let cut = low - start;
  while (cut > 0 && !/[ \n]/.test(text[cut - 1])) cut--;
  return start + cut;
}

function cutIn(editor: Editor, parent: Node, start: number, end: number, zoom: number): number | null {
  const places: number[] = [];
  let pos = start;
  for (let i = 0; i < parent.childCount; pos += parent.child(i++).nodeSize) {
    places.push(pos);
    const child = parent.child(i);
    if (boxOf(editor, pos).bottom <= end + SLACK) continue;
    if (child.type.name === "paragraph" && child.content.size) {
      const cut = cutInside(editor, child, pos, end, zoom);
      if (cut === null) continue;
      if (cut > pos + 1) return cut;
    } else if (child.type.name === "blockquote") {
      const cut = cutIn(editor, child, pos + 1, end, zoom);
      if (cut !== null) return cut;
    }
    if (i === 0) return null; // alone it is larger than the sheet: nothing to do
    // A title goes along with the text under it.
    let first = i;
    while (first > 1 && parent.child(first - 1).type.name === "heading") first--;
    return places[first];
  }
  return null;
}

// The place from which the text does not fit in the page, or null. `extra`: see overBy.
export const findCut = (editor: Editor, extra = 0) =>
  onSheet(editor, ({ end, zoom }) => cutIn(editor, editor.state.doc, 0, end + extra * zoom, zoom));

// How much an imported page is longer than its sheet only because this browser draws it a little
// differently from the program that made it. The reader squeezes the same pages: see fitSheet.
export const overBy = (editor: Editor) =>
  onSheet(editor, ({ end, room, zoom }) => {
    const { doc } = editor.state;
    const over = boxOf(editor, doc.content.size - doc.lastChild!.nodeSize).bottom - end;
    return over > 0 && over <= 0.12 * room ? over / zoom : 0;
  }) ?? 0;

export const isBlank = (doc: Node) => doc.childCount === 1 && doc.firstChild!.type.name === "paragraph" && doc.firstChild!.content.size === 0;
const isParagraph = (node: Node | null | undefined) => node?.type.name === "paragraph";

// What goes between two pieces of a paragraph.
const joint = (editor: Editor, before: Node) =>
  before.content.size === 0 || /[ \n]$/.test(before.textBetween(0, before.content.size, undefined, "\n")) ? Fragment.empty : Fragment.from(editor.schema.text(" "));

// Each editor has a schema of its own, and refuses what comes from another.
const madeFor = (editor: Editor, nodes: Fragment) => Fragment.fromJSON(editor.schema, nodes.toJSON());

// Undoing in one page cannot undo in the other, so these moves are not in the history of either.
const quietly = (editor: Editor) => editor.state.tr.setMeta("addToHistory", false);

function putCursor(editor: Editor, pos: number, marks: Editor["state"]["storedMarks"] = null) {
  editor.view.focus();
  const { tr } = editor.state;
  editor.view.dispatch(tr.setSelection(Selection.near(tr.doc.resolve(pos))).setStoredMarks(marks).scrollIntoView());
}

// At once, for the next key: the focus command of the editor waits for a frame.
export const goToStart = (editor: Editor) => putCursor(editor, 0);
export const goToEnd = (editor: Editor) => putCursor(editor, Selection.atEnd(editor.state.doc).head);

// Moves what comes after the cut to the start of the next page, with the cursor if it was there.
export function pushDown(editor: Editor, next: Editor, cut: number) {
  const { doc, selection, storedMarks } = editor.state;
  const at = doc.resolve(cut);
  const inside = at.parent.isTextblock;
  const before = inside ? at.parent.textBetween(0, at.parentOffset, undefined, "\n") : "";
  const newLine = before.endsWith("\n"); // of a verse: there the rest is a paragraph of its own
  const mark = (nodes: Fragment): Fragment => {
    const first = nodes.firstChild!;
    return nodes.replaceChild(0, first.isTextblock ? first.type.create({ ...first.attrs, continues: true }, first.content) : first.copy(mark(first.content)));
  };
  const rest = doc.cut(cut).content;
  let moved = madeFor(next, inside && !newLine ? mark(rest) : rest);
  const follows = editor.view.hasFocus() && selection.head >= cut;

  const into = quietly(next);
  const target = next.state.doc;
  const last = moved.lastChild!;
  if (isBlank(target)) into.replaceWith(0, target.content.size, moved);
  else {
    if (target.firstChild!.attrs.continues && isParagraph(last)) {
      into.insert(1, last.content.append(joint(next, last))).setNodeMarkup(0, undefined, last.attrs);
      moved = moved.cut(0, moved.size - last.nodeSize);
    }
    if (moved.size) into.insert(0, moved);
  }
  next.view.dispatch(into); // first, so that the text is never in neither

  const out = quietly(editor);
  for (let depth = 0; depth < at.depth; depth++) out.delete(at.after(depth + 1), at.end(depth));
  const spaces = newLine ? 1 : before.length - before.trimEnd().length;
  out.delete(cut - spaces, at.end());
  editor.view.dispatch(out);

  if (follows) putCursor(next, selection.head - cut + at.depth, storedMarks);
}

// Brings back the rest of a paragraph that was cut at the end of the page, when there is a line for it.
export function pullUp(editor: Editor, next: Editor) {
  const { doc } = editor.state;
  const last = doc.lastChild!;
  const rest = next.state.doc.firstChild!;
  if (!isParagraph(last) || !isParagraph(rest) || !rest.attrs.continues) return false;
  const start = doc.content.size - last.nodeSize;
  const fits = onSheet(editor, ({ end, zoom }) => end - boxOf(editor, start).bottom >= lineHeight(editor, start, zoom));
  if (!fits) return false;

  const { head } = next.state.selection;
  const follows = next.view.hasFocus() && head < rest.nodeSize;
  const space = joint(editor, last);
  const to = doc.content.size - 1;
  editor.view.dispatch(quietly(editor).insert(to, space.append(madeFor(editor, rest.content))));
  const out = quietly(next);
  if (next.state.doc.childCount > 1) out.delete(0, rest.nodeSize);
  else out.delete(1, rest.nodeSize - 1).setNodeAttribute(0, "continues", false);
  next.view.dispatch(out);
  if (follows) putCursor(editor, to + space.size + head - 1);
  return true;
}

// Backspace at the start of a page: its first paragraph joins the last one of the page before.
export function joinPages(previous: Editor, editor: Editor) {
  const { doc, tr } = editor.state;
  const first = doc.firstChild!;
  const last = previous.state.doc.lastChild!;
  if (isParagraph(first) && first.content.size === 0 && doc.childCount > 1) {
    editor.view.dispatch(tr.delete(0, first.nodeSize));
  } else if (isParagraph(first) && first.content.size > 0 && !first.attrs.continues && isParagraph(last) && last.content.size > 0) {
    editor.view.dispatch(tr.setNodeAttribute(0, "continues", true));
    return;
  }
  goToEnd(previous);
}
