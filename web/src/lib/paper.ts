import type { CSSProperties } from "react";

// How the pages of a book look, as api/format.go keeps it. Lengths are in points.
export type Format = {
  width: number;
  height: number;
  top: number; // the margins
  right: number;
  bottom: number;
  left: number;
  font: string; // "" for the one of the app
  size: number;
  line: number; // times the natural height of a line of the font
  exact: number; // the height of the lines, instead of `line`, when it is not 0
  align: "left" | "justify";
  indent: number;
  before: number;
  after: number;
  fixed: boolean; // its pages are those of the imported file, each one a sheet
};

// For a book that was not imported, close to how the editor shows one without a format.
export const NEW_FORMAT: Format = {
  width: 453.5, height: 652, top: 64, right: 56.7, bottom: 64, left: 56.7,
  font: "", size: 12, line: 1.15, exact: 0, align: "justify", indent: 18, before: 0, after: 0, fixed: false,
};

const PX = 96 / 72; // pixels in a point

const OWN: Record<string, string> = {
  "": "var(--font-literata)",
  Literata: "var(--font-literata)",
  Alegreya: "var(--font-alegreya)",
  "Atkinson Hyperlegible": "var(--font-atkinson)",
};
const SANS = /arial|helvet|calibri|carlito|verdana|tahoma|segoe|aptos|trebuchet|roboto|sans/i;

// The font may not be on this computer: then another of the same kind.
export const fontStack = (name: string) =>
  OWN[name] ? `${OWN[name]}, serif` : SANS.test(name) ? `'${name}', Carlito, Arial, sans-serif` : `'${name}', var(--font-literata), serif`;

const naturals = new Map<string, number>();

// The height of a line of the font, in letter sizes. Word multiplies it, and CSS has no way to.
export function naturalLine(font: string) {
  const known = naturals.get(font);
  if (known) return known;
  const probe = document.createElement("div");
  probe.style.cssText = "position:absolute;visibility:hidden;font-size:1000px;line-height:normal";
  probe.style.fontFamily = fontStack(font);
  probe.textContent = "x";
  document.body.append(probe);
  const height = probe.getBoundingClientRect().height / 1000;
  probe.remove();
  naturals.set(font, height);
  return height;
}

export function sheetSize(f: Format) {
  return {
    width: f.width * PX,
    height: f.height * PX,
    textWidth: (f.width - f.left - f.right) * PX,
    textHeight: (f.height - f.top - f.bottom) * PX,
    letter: f.size * PX,
  };
}

// For an element with the class on-paper: what globals.css needs to draw the pages inside it.
export function paperStyle(f: Format): CSSProperties {
  const natural = naturalLine(f.font);
  return {
    "--paper-width": `${f.width}pt`,
    "--paper-height": `${f.height}pt`,
    "--paper-top": `${f.top}pt`,
    "--paper-right": `${f.right}pt`,
    "--paper-bottom": `${f.bottom}pt`,
    "--paper-left": `${f.left}pt`,
    "--book-font": fontStack(f.font),
    "--book-size": `${f.size}pt`,
    "--book-line": f.exact ? f.exact / f.size : f.line * natural,
    "--book-align": f.align,
    "--book-indent": `${f.indent}pt`,
    "--book-before": `${f.before}pt`,
    "--book-after": `${f.after}pt`,
    "--natural": natural,
  } as CSSProperties;
}

// The look of a paragraph, or of some letters: "--align: justify; --size: 14pt".
export const onlyFormat = (css: string | null) =>
  (css ?? "")
    .split(";")
    .map((part) => part.trim())
    .filter((part) => part.startsWith("--"))
    .join("; ");

export const readFormat = (format: string, name: string) =>
  format.split("; ").find((part) => part.startsWith(`--${name}: `))?.slice(name.length + 4) ?? "";

export const writeFormat = (format: string, name: string, value: string) =>
  [...format.split("; ").filter((part) => part && !part.startsWith(`--${name}: `)), ...(value ? [`--${name}: ${value}`] : [])].join("; ");
