import { Extension, Mark } from "@tiptap/react";
import { onlyFormat } from "./paper";

const format = {
  default: "",
  parseHTML: (element: HTMLElement) => onlyFormat(element.getAttribute("style")),
  renderHTML: ({ format }: Record<string, string>) => (format ? { style: format } : {}),
};

// How a paragraph looks on paper, where it is not like the others of the book.
export const ParagraphFormat = Extension.create({
  name: "paragraphFormat",
  addGlobalAttributes: () => [{ types: ["paragraph", "heading"], attributes: { format } }],
});

// Letters of another size or font.
export const Letters = Mark.create({
  name: "letters",
  addAttributes: () => ({ format }),
  parseHTML: () => [{ tag: "span[style]", getAttrs: (element) => (onlyFormat(element.getAttribute("style")) ? null : false) }],
  renderHTML: ({ HTMLAttributes }) => ["span", HTMLAttributes, 0],
});
