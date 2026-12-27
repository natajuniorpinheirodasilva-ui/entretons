import { Mark, type Editor } from "@tiptap/react";

export type SoundMark = { sound: number; loop: boolean };

// The words where a sound effect plays, as api/richtext.go keeps them.
export const SoundEffect = Mark.create({
  name: "sound",
  inclusive: false,
  addAttributes: () => ({
    sound: {
      default: 0,
      parseHTML: (element) => Number(element.getAttribute("data-sound")),
      renderHTML: ({ sound }) => ({ "data-sound": sound }),
    },
    loop: {
      default: false,
      parseHTML: (element) => element.getAttribute("data-loop") === "true",
      renderHTML: ({ loop }) => (loop ? { "data-loop": "true" } : {}),
    },
  }),
  parseHTML: () => [{ tag: "span[data-sound]" }],
  renderHTML: ({ HTMLAttributes }) => ["span", HTMLAttributes, 0],
});

// Selects the words an effect goes on: those chosen or, with only the cursor, the effect or the
// word around it. False when there is none.
export function selectSoundWords(editor: Editor) {
  if (!editor.state.selection.empty) return true;
  if (editor.isActive("sound")) return editor.commands.extendMarkRange("sound");
  const { $from, from } = editor.state.selection;
  const text = $from.parent.textBetween(0, $from.parent.content.size, undefined, "\n");
  const before = text.slice(0, $from.parentOffset).match(/[\p{L}\p{N}-]*$/u)![0].length;
  const after = text.slice($from.parentOffset).match(/^[\p{L}\p{N}-]*/u)![0].length;
  return before + after > 0 && editor.commands.setTextSelection({ from: from - before, to: from + after });
}
