import { ArrowDown, ArrowUp, BookCopy, BookMarked, BookX, ChevronRight, FileText, Pencil, Trash2 } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import type { Page } from "@/lib/api";
import type { Chapter } from "@/lib/chapters";
import { UNTITLED } from "@/lib/library";
import { goToPage, songName, type Scene } from "@/lib/scenes";
import Cover from "./Cover";
import Menu from "./Menu";

export type ChapterAction = "rename" | "up" | "down" | "join" | "move" | "delete";

type Props = {
  title: string;
  chapters: Chapter[];
  scenes: Scene[];
  currentId: number | undefined;
  onRename: () => void;
  onNavigate: () => void;
  onChapter: (action: ChapterAction, index: number) => void;
  onNewChapter: () => void;
  onDeletePage: (page: Page) => void;
};

const openingWords = (page: Page) => page.text.trim().split("\n")[0].slice(0, 80);

export default function Sidebar(props: Props) {
  const { title, chapters, scenes, currentId, onRename, onNavigate, onChapter } = props;
  const nav = useRef<HTMLElement>(null);
  // Only the current chapter is open, unless the person opened or closed one by hand.
  const [toggled, setToggled] = useState<Record<number, boolean>>({});
  const songs = new Map(scenes.filter((s) => s.source).map((s) => [s.source!.id, s]));

  // Keep the current page in sight in a long list.
  useEffect(() => {
    const list = nav.current;
    const row = list?.querySelector("[aria-current]");
    if (!list || !row) return;
    const box = list.getBoundingClientRect();
    const { top, bottom } = row.getBoundingClientRect();
    if (top < box.top || bottom > box.bottom) list.scrollTop += (top + bottom - box.top - box.bottom) / 2;
  }, [currentId]);

  const go = (id: number) => {
    goToPage(id);
    onNavigate();
  };

  return (
    <aside className="sidebar">
      <div className="brand">
        <Link href="/" className="home" aria-label="Biblioteca" title="Biblioteca">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/icon.svg" alt="" width={28} height={28} />
        </Link>
        <button className="book-title" title="Mudar o título do livro" onClick={onRename}>
          <span>{title || UNTITLED}</span>
          <Pencil size={16} />
        </button>
      </div>
      <nav ref={nav} aria-label="Capítulos">
        {chapters.map((chapter, index) => {
          const first = chapter.pages[0].page.id;
          const isCurrent = chapter.pages.some(({ page }) => page.id === currentId);
          // A book without chapters is just its list of pages.
          const plain = chapters.length === 1 && !chapter.title;
          const open = plain || (toggled[first] ?? isCurrent);
          return (
            <section key={first} className="chapter" data-current={isCurrent || undefined}>
              {!plain && (
                <h2>
                  <button
                    className="chevron"
                    aria-label={open ? "Esconder páginas" : "Mostrar páginas"}
                    aria-expanded={open}
                    onClick={() => setToggled({ ...toggled, [first]: !open })}
                  >
                    <ChevronRight size={16} />
                  </button>
                  <button className="chapter-name" onClick={() => go(first)}>
                    {chapter.title || "Início"}
                  </button>
                  <span className="folio">{chapter.pages[0].number}</span>
                  <Menu label={`Opções do capítulo ${chapter.title || "Início"}`}>
                    <button onClick={() => onChapter("rename", index)}>
                      <BookMarked size={18} />
                      {chapter.title ? "Renomear" : "Dar um título"}
                    </button>
                    <button
                      onClick={() => onChapter("up", index)}
                      // Above the pages without a title it would swallow them.
                      disabled={!chapter.title || index === 0 || !chapters[index - 1].title}
                    >
                      <ArrowUp size={18} />
                      Mover para cima
                    </button>
                    <button onClick={() => onChapter("down", index)} disabled={!chapter.title || index === chapters.length - 1}>
                      <ArrowDown size={18} />
                      Mover para baixo
                    </button>
                    {chapter.title && index > 0 && (
                      <button onClick={() => onChapter("join", index)}>
                        <BookX size={18} />
                        Juntar ao capítulo anterior
                      </button>
                    )}
                    <button onClick={() => onChapter("move", index)}>
                      <BookCopy size={18} />
                      Mover para outro livro
                    </button>
                    <button className="danger" onClick={() => onChapter("delete", index)}>
                      <Trash2 size={18} />
                      Excluir capítulo
                    </button>
                  </Menu>
                </h2>
              )}
              {open && (
                <ol>
                  {chapter.pages.map(({ page, number }) => {
                    const song = songs.get(page.id);
                    return (
                      <li key={page.id}>
                        <button onClick={() => go(page.id)} aria-current={page.id === currentId ? "page" : undefined}>
                          {song ? (
                            <span title={`Música: ${songName(page)}`}>
                              <Cover color={song.color} art={song.art} size={18} />
                            </span>
                          ) : (
                            <FileText size={18} strokeWidth={1.6} />
                          )}
                          <span className="opening">{openingWords(page) || "Página em branco"}</span>
                          <span className="folio">{number}</span>
                        </button>
                        <button
                          className="row-delete"
                          aria-label={`Excluir página ${number}`}
                          title="Excluir página"
                          onClick={() => props.onDeletePage(page)}
                        >
                          <Trash2 size={16} />
                        </button>
                      </li>
                    );
                  })}
                </ol>
              )}
            </section>
          );
        })}
      </nav>
      <button className="new-chapter" onClick={props.onNewChapter}>
        <BookMarked size={18} />
        Novo capítulo
      </button>
    </aside>
  );
}
