import type { Page } from "./api";

export type Chapter = { title: string; pages: { page: Page; number: number }[] };

// Same rule as isChapterTitle in api/paginate.go. "Parte" is also an everyday word, so it needs a number.
const TITLE =
  /^((cap[íi]tulo|chapter|pr[óo]logo|prologue|ep[íi]logo|epilogue)|(parte|part)\s+(\d+|[ivx]+|uma?|dois|duas|tr[êe]s|quatro|cinco|one|two|three|four|five))([\s:.–—-].*)?$/iu;

export function titleInText(text: string) {
  const line = text.trimStart().split("\n", 1)[0].trim();
  const capital = /^[CPE]/.test(line);
  return capital && line.length <= 60 && !line.endsWith(",") && TITLE.test(line) ? line : "";
}

const ENTITIES: Record<string, string> = { "&amp;": "&", "&lt;": "<", "&gt;": ">", "&nbsp;": " " };

// The first text formatted as a chapter title on the page.
export function headingIn(html: string) {
  for (const [, inside] of html.matchAll(/<h2[^>]*>(.*?)<\/h2>/g)) {
    const title = inside.replace(/<[^>]*>/g, " ").replace(/&\w+;/g, (e) => ENTITIES[e] ?? e).replace(/\s+/g, " ").trim();
    if (title) return title;
  }
  return "";
}

// The name given by hand wins over a title written on the page.
export const chapterTitle = (page: Page) => page.chapter || headingIn(page.html) || titleInText(page.text);

// Pages before the first chapter form one without a title.
export function toChapters(pages: Page[]): Chapter[] {
  const chapters: Chapter[] = [];
  pages.forEach((page, i) => {
    const title = chapterTitle(page);
    if (title || i === 0) chapters.push({ title, pages: [] });
    chapters[chapters.length - 1].pages.push({ page, number: i + 1 });
  });
  return chapters;
}

export const escapeText = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

// The page's HTML with its chapter title replaced, or written at the top when it has none.
// Without a title, the one it has is taken out.
export function withTitle(page: Page, title: string) {
  const heading = title && `<h2>${escapeText(title)}</h2>`;
  if (headingIn(page.html)) {
    let done = false;
    return page.html.replace(/<h2[^>]*>(.*?)<\/h2>/g, (all) => {
      if (done || !headingIn(all)) return all;
      done = true;
      return heading;
    });
  }
  if (titleInText(page.text)) return page.html.replace(/^<p[^>]*>.*?<\/p>/, () => heading);
  return heading + page.html;
}
