import type { Page } from "./api";
import { escapeText, headingIn, titleInText, type Chapter } from "./chapters";

// The writer's pages of a chapter as one text, to be laid out again for the reader's screen.
// data-page marks where each one starts, and data-scene where the music changes: a new screen starts
// there, so the song comes in together with its first words.
export function chapterFlow(chapter: Chapter, sceneOf: (page: Page) => number, empty = true) {
  let html = "";
  let scene: number | null = null;
  const first = chapter.pages[0].page;
  if (first.chapter && !headingIn(first.html) && titleInText(first.text) !== first.chapter)
    html += `<h2>${escapeText(first.chapter)}</h2>`;

  for (const { page } of chapter.pages) {
    if (!page.text.trim()) continue;
    const mark = `data-page="${page.id}"`;
    const changes = scene !== null && scene !== sceneOf(page);
    scene = sceneOf(page);
    if (!changes && html.endsWith("</p>") && /^<p[^>]*data-continues/.test(page.html)) {
      // An import cut this paragraph in two at the end of a page.
      html = html.slice(0, -"</p>".length) + ` <span ${mark}></span>` + page.html.replace(/^<p[^>]*>/, "");
    } else {
      html += page.html.replace(/^<\w+/, (tag) => `${tag} ${mark}${changes ? " data-scene" : ""}`);
    }
  }
  // Empty paragraphs are how many writers leave space on paper.
  return empty ? html : html.replace(/<p(?: [^>]*)?><\/p>/g, "");
}

// The same with each page on a sheet of its own, as in the imported file.
export function sheetFlow(chapter: Chapter) {
  const pages = chapter.pages.filter(({ page }) => page.text.trim());
  return pages
    .map(({ page }, i) => {
      const runsOn = /^<p[^>]*data-continues/.test(pages[i + 1]?.page.html ?? "");
      return `<section data-page="${page.id}"${runsOn ? " data-runs-on" : ""}>${page.html}</section>`;
    })
    .join("");
}

// Firefox does not start a column where it is told to: what is left of the one before is filled.
function startColumn(element: HTMLElement, root: HTMLElement, height: number, scale: number) {
  const top = (element.getClientRects()[0].top - root.getBoundingClientRect().top) / scale;
  if (top < 1 || !element.previousElementSibling) return;
  const filler = document.createElement("div");
  filler.dataset.filler = "";
  filler.style.height = `${Math.floor(height - top)}px`;
  element.before(filler);
}

// This browser may give a page some lines more than the program that made it: they get a little
// closer, so that the page still ends where it did. A page much longer than the sheet, because it
// was written here or because the file does not tell all its ends, goes on in another.
function fitSheet(page: HTMLElement, height: number, scale: number) {
  page.style.removeProperty("--squeeze");
  for (let squeeze = 1; squeeze > 0.88; ) {
    const parts = [...page.getClientRects()].map((r) => r.height / scale).filter((h) => h > 2);
    const rest = parts.at(-1) ?? 0;
    const full = (parts.length - 1) * height;
    if (parts.length < 2 || rest > 0.12 * height) break;
    squeeze = Math.min(squeeze - 0.01, (squeeze * full) / (full + rest));
    page.style.setProperty("--squeeze", String(squeeze));
  }
}

// Puts each sheet, and each change of music, at the start of a column.
export function arrangeColumns(root: HTMLElement, height: number, scale: number) {
  for (const filler of root.querySelectorAll("[data-filler]")) filler.remove();
  for (const element of root.querySelectorAll<HTMLElement>("section[data-page], [data-scene]")) {
    startColumn(element, root, height, scale);
    if (element.matches("section")) fitSheet(element, height, scale);
  }
}

export type Mark = { page: number; at: number };

// A sound effect and the words to click for it. Bold, or a new paragraph, splits them in pieces.
export type Cue = { sound: number; loop: boolean; from: number; to: number; words: HTMLElement[] };

// Finds places in a chapter laid out in columns, one column per screen. Places are counted in
// letters from the start of the chapter, so they survive a change of font size or window.
export class Columns {
  readonly length: number;
  readonly marks: Mark[] = [];
  private cues: Cue[] = [];
  private nodes: { node: Text; at: number }[] = [];

  constructor(
    private root: HTMLElement,
    private step: number, // from the start of a column to the next
  ) {
    let at = 0;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const node = walker.currentNode;
      if (node instanceof Text) {
        if (node.length > 0) this.nodes.push({ node, at });
        const words = node.parentElement?.closest<HTMLElement>("[data-sound]");
        if (words) {
          const sound = Number(words.dataset.sound);
          const loop = words.dataset.loop === "true";
          const last = this.cues.at(-1);
          if (last && last.sound === sound && last.loop === loop && last.to === at) {
            last.to += node.length;
            if (!last.words.includes(words)) last.words.push(words);
          } else this.cues.push({ sound, loop, from: at, to: at + node.length, words: [words] });
        }
        at += node.length;
      } else if (node instanceof HTMLElement && node.dataset.page) {
        this.marks.push({ page: Number(node.dataset.page), at });
      }
    }
    this.length = at;
    for (const { words } of this.cues) {
      words[0].setAttribute("role", "button");
      words.at(-1)!.dataset.icon = ""; // takes room, so it comes before anything is measured
    }
  }

  private columnIn(node: Text, index: number, left: number) {
    const range = document.createRange();
    // Spaces swallowed by a line break have no place on the screen: try the next letter.
    for (let i = index; i < Math.min(node.length, index + 4); i++) {
      range.setStart(node, i);
      range.setEnd(node, i + 1);
      const box = range.getClientRects()[0];
      if (box) return Math.max(0, Math.floor((box.left - left + 2) / this.step));
    }
    return null;
  }

  // The column where a place is.
  columnAt(at: number) {
    const left = this.root.getBoundingClientRect().left;
    let n = this.nodes.findLastIndex((x) => x.at <= at);
    if (n < 0) return 0;
    let index = Math.min(at - this.nodes[n].at, this.nodes[n].node.length - 1);
    for (; n < this.nodes.length; n++, index = 0) {
      const column = this.columnIn(this.nodes[n].node, index, left);
      if (column !== null) return column;
    }
    return 0;
  }

  // The first letter of a column.
  startOf(column: number) {
    let low = 0;
    let high = this.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (this.columnAt(middle) >= column) high = middle;
      else low = middle + 1;
    }
    return low;
  }

  // The sound effect a piece of the text belongs to.
  cueAt(target: Element) {
    const piece = target.closest<HTMLElement>("[data-sound]");
    return piece ? this.cues.find((c) => c.words.includes(piece)) : undefined;
  }

  // The sound effects on a screen, the only ones the Tab key goes to.
  cuesOn(column: number, count: number) {
    if (this.cues.length === 0) return [];
    const start = column === 0 ? 0 : this.startOf(column);
    const end = column >= count - 1 ? this.length : this.startOf(column + 1);
    return this.cues.filter((c) => {
      const here = c.from < end && c.to > start;
      c.words[0].tabIndex = here ? 0 : -1;
      return here;
    });
  }
}
