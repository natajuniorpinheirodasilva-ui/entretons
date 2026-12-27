import {
  AlignCenter,
  AlignJustify,
  AlignLeft,
  AlignRight,
  AudioLines,
  BookType,
  Bold,
  Italic,
  Redo2,
  Strikethrough,
  Underline,
  Undo2,
  type LucideIcon,
} from "lucide-react";
import { readFormat, writeFormat, type Format } from "@/lib/paper";
import { useEditorState, type Editor } from "@tiptap/react";

const BLOCKS = [
  { value: "text", label: "Texto" },
  { value: "chapter", label: "Título de capítulo" },
  { value: "subtitle", label: "Subtítulo" },
  { value: "quote", label: "Citação" },
];

const SIZES = [8, 9, 10, 10.5, 11, 12, 13, 14, 16, 18, 20, 24, 28, 32, 36, 48, 72];

type Props = { editor: Editor | null; format: Format | null; onSound: () => void; onFormat: () => void };

const blockFormat = (editor: Editor): string => editor.getAttributes(editor.isActive("heading") ? "heading" : "paragraph").format ?? "";

function setAlign(editor: Editor, align: "left" | "justify") {
  const type = editor.isActive("heading") ? "heading" : "paragraph";
  editor.chain().focus().unsetTextAlign().updateAttributes(type, { format: writeFormat(blockFormat(editor), "align", align) }).run();
}

// Acts on the page being written. Before any page is, everything is off.
export default function Toolbar({ editor, format, onSound, onFormat }: Props) {
  const state = useEditorState({
    editor,
    selector: ({ editor }) =>
      editor && !editor.isDestroyed
        ? {
            block: editor.isActive("heading", { level: 2 })
              ? "chapter"
              : editor.isActive("heading", { level: 3 })
                ? "subtitle"
                : editor.isActive("blockquote")
                  ? "quote"
                  : "text",
            bold: editor.isActive("bold"),
            italic: editor.isActive("italic"),
            underline: editor.isActive("underline"),
            strike: editor.isActive("strike"),
            center: editor.isActive({ textAlign: "center" }),
            right: editor.isActive({ textAlign: "right" }),
            justify: (readFormat(blockFormat(editor), "align") || format?.align) === "justify",
            size: parseFloat(readFormat(editor.getAttributes("letters").format ?? "", "size") || readFormat(blockFormat(editor), "size")) || format?.size || 0,
            sound: editor.isActive("sound"),
            undo: editor.can().undo(),
            redo: editor.can().redo(),
          }
        : null,
  });

  const setBlock = (block: string) => {
    if (!editor) return;
    const chain = editor.chain().focus();
    if (editor.isActive("blockquote")) chain.lift("blockquote");
    if (block === "chapter") chain.setHeading({ level: 2 });
    else if (block === "subtitle") chain.setHeading({ level: 3 });
    else chain.setParagraph();
    if (block === "quote") chain.setBlockquote();
    chain.run();
  };

  const button = (Icon: LucideIcon, label: string, on: boolean | undefined, act: (e: Editor) => void, disabled = !state) => (
    <button
      className="tool"
      aria-label={label}
      title={label}
      aria-pressed={on}
      disabled={disabled}
      onMouseDown={(e) => e.preventDefault()} // keeps the text selected
      onClick={() => editor && act(editor)}
    >
      <Icon size={18} />
    </button>
  );

  return (
    <div className="toolbar" role="toolbar" aria-label="Formatação">
      {button(Undo2, "Desfazer (Ctrl+Z)", undefined, (e) => e.chain().focus().undo().run(), !state?.undo)}
      {button(Redo2, "Refazer (Ctrl+Y)", undefined, (e) => e.chain().focus().redo().run(), !state?.redo)}
      <span className="tool-gap" />
      <select aria-label="Tipo de texto" value={state?.block ?? "text"} disabled={!state} onChange={(e) => setBlock(e.target.value)}>
        {BLOCKS.map((b) => (
          <option key={b.value} value={b.value}>
            {b.label}
          </option>
        ))}
      </select>
      {format && (
        <select
          aria-label="Tamanho da letra"
          title="Tamanho da letra"
          value={state?.size ?? ""}
          disabled={!state}
          onChange={(e) =>
            editor?.chain().focus().setMark("letters", { format: writeFormat(editor.getAttributes("letters").format ?? "", "size", `${e.target.value}pt`) }).run()
          }
        >
          {!state && <option value="">–</option>}
          {[...new Set([...SIZES, ...(state ? [state.size] : [])])].sort((a, b) => a - b).map((n) => (
            <option key={n} value={n}>
              {String(n).replace(".", ",")}
            </option>
          ))}
        </select>
      )}
      <span className="tool-gap" />
      {button(Bold, "Negrito (Ctrl+B)", state?.bold, (e) => e.chain().focus().toggleBold().run())}
      {button(Italic, "Itálico (Ctrl+I)", state?.italic, (e) => e.chain().focus().toggleItalic().run())}
      {button(Underline, "Sublinhado (Ctrl+U)", state?.underline, (e) => e.chain().focus().toggleUnderline().run())}
      {button(Strikethrough, "Riscado", state?.strike, (e) => e.chain().focus().toggleStrike().run())}
      <span className="tool-gap" />
      {button(AlignLeft, "Alinhar à esquerda", state ? !state.center && !state.right && !(format && state.justify) : undefined, (e) => (format ? setAlign(e, "left") : e.chain().focus().unsetTextAlign().run()))}
      {button(AlignCenter, "Centralizar", state?.center, (e) => e.chain().focus().setTextAlign("center").run())}
      {button(AlignRight, "Alinhar à direita", state?.right, (e) => e.chain().focus().setTextAlign("right").run())}
      {format && button(AlignJustify, "Alinhar as duas margens", state ? !state.center && !state.right && state.justify : undefined, (e) => setAlign(e, "justify"))}
      <span className="tool-gap" />
      <button
        className="tool tool-sound"
        title="Colocar um efeito sonoro na palavra ou no trecho selecionado"
        aria-pressed={state?.sound}
        disabled={!state}
        onMouseDown={(e) => e.preventDefault()}
        onClick={onSound}
      >
        <AudioLines size={18} />
        Som
      </button>
      <button className="tool tool-sound" title="Papel, margens e letra do livro" onClick={onFormat}>
        <BookType size={18} />
        Página
      </button>
    </div>
  );
}
