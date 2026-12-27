import { Extension, type Editor } from "@tiptap/react";
import { readFormat, writeFormat } from "./paper";

const STEP = 35.4; // points: 1.25 cm, as in Word
const MOST = 5 * STEP;

const points = (value: string) => parseFloat(value) || 0;

// Moves the first line of the selected paragraphs. Taking it back also undoes the margin that some
// imported paragraphs have on the whole left side.
function move(editor: Editor, by: 1 | -1) {
  const { state, view } = editor;
  const { tr } = state;
  state.doc.nodesBetween(state.selection.from, state.selection.to, (node, pos) => {
    if (!node.isTextblock) return true;
    const element = view.nodeDOM(pos);
    if (!(element instanceof HTMLElement) || node.attrs.textAlign || node.attrs.continues) return false;
    let format: string = node.attrs.format;
    const css = getComputedStyle(element);
    const now = points(css.textIndent) * 0.75; // from pixels
    const margin = points(readFormat(format, "start"));
    if (by < 0 && now < 1 && margin > 0) {
      const left = margin - STEP;
      format = writeFormat(format, "start", left > 1 ? `${left.toFixed(1)}pt` : "");
    } else {
      const next = by > 0 ? (now < STEP - 1 ? STEP : Math.min(MOST, now + STEP)) : now - STEP;
      // Where paragraphs already start without an indent, there is nothing to say.
      const plain = css.getPropertyValue("--book-indent").trim() === "0pt";
      format = writeFormat(format, "indent", next > 1 ? `${next.toFixed(1)}pt` : plain ? "" : "0pt");
    }
    if (format !== node.attrs.format) tr.setNodeAttribute(pos, "format", format);
    return false;
  });
  if (tr.docChanged) view.dispatch(tr.scrollIntoView());
  return true; // Tab never leaves the text
}

export const Indent = Extension.create({
  name: "indent",
  priority: 1000, // before the Backspace that joins paragraphs
  addKeyboardShortcuts: () => ({
    Tab: ({ editor }) => move(editor, 1),
    "Shift-Tab": ({ editor }) => move(editor, -1),
    // At the start of a paragraph moved by hand, or by the imported file, it goes back first.
    Backspace: ({ editor }) => {
      const { empty, $from } = editor.state.selection;
      if (!empty || $from.parentOffset > 0 || !$from.parent.isTextblock) return false;
      const { format, textAlign, continues } = $from.parent.attrs;
      if (textAlign || continues) return false;
      return points(readFormat(format, "indent")) > 0 || points(readFormat(format, "start")) > 0 ? move(editor, -1) : false;
    },
  }),
});
