import { TextAlign } from "@tiptap/extension-text-align";
import { Placeholder } from "@tiptap/extensions";
import { EditorContent, Extension, useEditor, type Editor } from "@tiptap/react";
import { StarterKit } from "@tiptap/starter-kit";
import { useEffect, useRef, useState } from "react";
import { Selection } from "@tiptap/pm/state";
import { Indent } from "@/lib/indent";
import { Letters, ParagraphFormat } from "@/lib/paperMarks";
import { SoundEffect } from "@/lib/soundMark";
import type { Edge } from "@/lib/usePageFlow";

type Props = {
  id: number;
  html: string;
  number: number;
  focused: boolean; // start writing here
  awake: boolean; // needs its editor, even far from the screen
  onText: (id: number, html: string, text: string) => void;
  onFocus: (editor: Editor) => void;
  onCurrent: (id: number) => void;
  onLive: (id: number, editor: Editor | null) => void;
  onEdge: (id: number, edge: Edge) => boolean;
};

// Marks the rest of a paragraph that an import cut at the end of a page: reading joins the two again.
const Continues = Extension.create({
  name: "continues",
  addGlobalAttributes: () => [
    {
      types: ["paragraph"],
      attributes: {
        continues: {
          default: false,
          keepOnSplit: false,
          parseHTML: (element) => element.getAttribute("data-continues") === "true",
          renderHTML: ({ continues }) => (continues ? { "data-continues": "true" } : {}),
        },
      },
    },
  ],
});

// The cursor goes from page to page as if they were one text.
const Edges = Extension.create<{ onEdge: (edge: Edge) => boolean }>({
  name: "edges",
  priority: 10, // when nothing else wants the key
  addOptions: () => ({ onEdge: () => false }),
  addKeyboardShortcuts() {
    const leave = (edge: Edge, line: boolean) => () => {
      const { state, view } = this.editor;
      const { empty, $head } = state.selection;
      const limit = edge === "down" ? Selection.atEnd(state.doc).$head : Selection.atStart(state.doc).$head;
      if (!empty || !(line ? $head.sameParent(limit) && view.endOfTextblock(edge === "down" ? "down" : "up") : $head.pos === limit.pos)) return false;
      return this.options.onEdge(edge);
    };
    return {
      Backspace: leave("join", false),
      ArrowLeft: leave("up", false),
      ArrowRight: leave("down", false),
      ArrowUp: leave("up", true),
      ArrowDown: leave("down", true),
    };
  },
});

// Only what api/richtext.go keeps.
const FORMATS = [
  StarterKit.configure({
    heading: { levels: [2, 3] },
    bulletList: false,
    orderedList: false,
    listItem: false,
    listKeymap: false,
    code: false,
    codeBlock: false,
    link: false,
    trailingNode: false,
  }),
  TextAlign.configure({ types: ["paragraph", "heading"], alignments: ["left", "center", "right"] }),
  Continues,
  SoundEffect,
  ParagraphFormat,
  Indent,
  Letters,
];

// An editor for each of the hundreds of pages of a novel would be slow to open, so a page is
// plain HTML until it gets near the screen.
export default function PageText(props: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(props.focused);

  useEffect(() => {
    if (near) return;
    const observer = new IntersectionObserver(([entry]) => entry.isIntersecting && setNear(true), { rootMargin: "100% 0px" });
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, [near]);

  return (
    <div ref={box} className="page-text">
      {near || props.awake ? <LiveText {...props} /> : <div className="prose" dangerouslySetInnerHTML={{ __html: props.html }} />}
    </div>
  );
}

function LiveText({ id, html, number, focused, onText, onFocus, onCurrent, onLive, onEdge }: Props) {
  const editor = useEditor({
    immediatelyRender: false,
    shouldRerenderOnTransaction: false,
    extensions: [
      ...FORMATS,
      Edges.configure({ onEdge: (edge) => onEdge(id, edge) }),
      Placeholder.configure({ placeholder: number === 1 ? "Comece a história…" : "Continue a história…" }),
    ],
    content: html,
    autofocus: focused && "end",
    editorProps: { attributes: { class: "prose", role: "textbox", "aria-multiline": "true", "aria-label": `Texto da página ${number}` } },
    onUpdate: ({ editor }) => onText(id, editor.isEmpty ? "" : editor.getHTML(), editor.getText({ blockSeparator: "\n\n" })),
    onFocus: ({ editor }) => {
      onFocus(editor);
      onCurrent(id);
    },
  });

  useEffect(() => {
    if (!editor) return;
    onLive(id, editor);
    return () => onLive(id, null);
  }, [id, editor, onLive]);

  // The page stays in place in the moment before the editor is ready.
  if (!editor) return <div className="prose" dangerouslySetInnerHTML={{ __html: html }} />;
  return <EditorContent editor={editor} className="live" />;
}
