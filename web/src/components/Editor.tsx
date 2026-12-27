"use client";

import { BookOpen, CloudCheck, CloudUpload, FilePlus, Music, PanelLeft, Upload } from "lucide-react";
import type { Editor as TextEditor } from "@tiptap/react";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import * as api from "@/lib/api";
import type { Page, PageMusic, Song, SongRange } from "@/lib/api";
import { chapterTitle, escapeText, toChapters, withTitle } from "@/lib/chapters";
import { paperStyle, type Format } from "@/lib/paper";
import { readUrl, UNTITLED, useBookId } from "@/lib/library";
import { songName, toScenes } from "@/lib/scenes";
import { selectSoundWords, type SoundMark } from "@/lib/soundMark";
import { usePageFlow } from "@/lib/usePageFlow";
import { usePageZoom } from "@/lib/usePageZoom";
import Dialog from "./Dialog";
import FormatDialog from "./FormatDialog";
import FileButton from "./FileButton";
import MusicPanel from "./MusicPanel";
import ModeButton from "./ModeButton";
import Notice from "./Notice";
import PageSheet, { type PageAction } from "./PageSheet";
import Sidebar, { type ChapterAction } from "./Sidebar";
import SoundDialog from "./SoundDialog";
import Toolbar from "./Toolbar";
import ZoomControl from "./ZoomControl";

const SAVE_DELAY_MS = 600;
const NO_SONG: Song = { audioFile: "", audioName: "", audioStart: 0, audioEnd: 0, audioLoop: true };
const SOUND_KEY = "book:sound";

type Change = { text: string; undo: () => Promise<unknown> };
type Pending = { html: string; timer: ReturnType<typeof setTimeout> };

export default function Editor() {
  const book = useBookId();
  const [pages, setPages] = useState<Page[] | null>(null);
  const [defaultSong, setDefaultSong] = useState<Song | null>(null);
  const [title, setTitle] = useState("");
  const [format, setFormat] = useState<{ now: Format | null; file: Format | null }>({ now: null, file: null });
  const [formatting, setFormatting] = useState(false); // choosing the format of the pages
  const [renaming, setRenaming] = useState(false); // the book
  const [writing, setWriting] = useState<TextEditor | null>(null); // the page the toolbar acts on
  const [currentId, setCurrentId] = useState<number | null>(null);
  const [playing, setPlaying] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [change, setChange] = useState<Change | null>(null); // the last one that can be undone
  const [fresh, setFresh] = useState<number | null>(null); // page just added, to go to
  const [revisions, setRevisions] = useState<Record<number, number>>({}); // see PageSheet
  const [sounding, setSounding] = useState<{ words: string; current: SoundMark | null } | null>(null); // choosing an effect
  const [startingChapter, setStartingChapter] = useState(false);
  const [moving, setMoving] = useState<{ ids: number[]; title: string; books: api.Book[] } | null>(null); // to another book
  const [promoting, setPromoting] = useState<Page | null>(null); // its song would replace the default
  const [removingDefault, setRemovingDefault] = useState(false);
  const [naming, setNaming] = useState<Page | null>(null); // chapter being named
  const [music, setMusic] = useState(false); // music panel open
  const [sidebar, setSidebar] = useState<boolean | null>(null); // null: open on wide screens only
  const pending = useRef(new Map<number, Pending>());
  const { pages: sheets, zoom, change: changeZoom } = usePageZoom();

  const run = useCallback(async (action: () => Promise<void>) => {
    try {
      await action();
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  useEffect(() => {
    Promise.all([api.listPages(book), api.getDefault(book), api.getBook(book)]).then(
      ([loaded, song, { title, format, fileFormat }]) => {
        setFormat({ now: format, file: fileFormat });
        setTitle(title);
        if (title) document.title = title;
        setPages(loaded);
        setDefaultSong(song);
        setPlaying(localStorage.getItem(SOUND_KEY) !== "off"); // on unless the person turned it off
      },
      (e: Error) => setError(e.message),
    );
  }, [book]);

  // Closing the tab must not lose the last words typed.
  useEffect(() => {
    const unsaved = pending.current;
    const flush = () => {
      for (const [id, { html, timer }] of unsaved) {
        clearTimeout(timer);
        api.saveText(id, html, true).catch(() => {});
      }
      unsaved.clear();
    };
    window.addEventListener("pagehide", flush);
    return () => {
      window.removeEventListener("pagehide", flush);
      flush(); // going to another screen of the app
    };
  }, []);

  const list = pages ?? [];
  const chapters = toChapters(list);
  const current = list.find((p) => p.id === currentId) ?? list[0];
  const scenes = toScenes(list, defaultSong);
  const scene = scenes.find((s) => s.pages.some(({ page }) => page === current));

  const patch = useCallback(
    (id: number, change: Partial<Page>) =>
      setPages((all) => all && all.map((p) => (p.id === id ? { ...p, ...change } : p))),
    [],
  );

  const dropPending = useCallback((id: number) => {
    clearTimeout(pending.current.get(id)?.timer);
    pending.current.delete(id);
    if (pending.current.size === 0) setSaving(false);
  }, []);

  const { awake, check, onLive, onEdge, isWriting } = usePageFlow({
    pages: list,
    fixed: !!format.now?.fixed,
    onCreate: async (page, before) => {
      try {
        const made = await api.createPage(book, before);
        setPages((all) => all && (all.some((p) => p.id === made.id) ? all : all.toSpliced(all.findIndex((p) => p.id === page.id) + 1, 0, made)));
        return made;
      } catch (e) {
        setError((e as Error).message);
        throw e;
      }
    },
    onDiscard: (id) => {
      dropPending(id);
      setPages((all) => all && all.filter((p) => p.id !== id));
      run(async () => void (await api.deletePages(book, [id])));
    },
  });

  const changeText = useCallback(
    (id: number, html: string, text: string) => {
      patch(id, { html, text });
      if (isWriting(id)) setCurrentId(id); // and not a page that only got what did not fit in another
      check(id);
      setChange(null);
      setSaving(true);
      clearTimeout(pending.current.get(id)?.timer);
      const timer = setTimeout(() => {
        pending.current.delete(id);
        run(async () => {
          await api.saveText(id, html);
          if (pending.current.size === 0) setSaving(false);
        });
      }, SAVE_DELAY_MS);
      pending.current.set(id, { html, timer });
    },
    [patch, run, check, isWriting],
  );

  // Changes which pages there are, or their order, always from the latest text.
  const arrange = (action: () => Promise<Change | void>) =>
    run(async () => {
      for (const [id, { html }] of [...pending.current]) {
        await api.saveText(id, html);
        dropPending(id);
      }
      const done = await action();
      let loaded = await api.listPages(book);
      if (loaded.length === 0) loaded = [await api.createPage(book)];
      setWriting(null); // its page may be gone
      setPages(loaded);
      setChange(done ?? null);
    });

  const undo = ({ undo }: Change) =>
    arrange(async () => {
      await undo();
    });

  const insertPage = (before: number, html = "") =>
    arrange(async () => {
      const page = await api.createPage(book, before, html);
      setFresh(page.id);
      setCurrentId(page.id);
    });
  // The page after this one, 0 at the end of the book.
  const after = (page: Page | undefined, steps = 1) => list[list.findIndex((p) => p.id === page?.id) + steps]?.id ?? 0;
  const addPage = () => insertPage(after(current));

  const addChapter = (title: string) => {
    const here = chapters.findIndex((c) => c.pages.some(({ page }) => page === current));
    insertPage(chapters[here + 1]?.pages[0].page.id ?? 0, `<h2>${escapeText(title)}</h2><p></p>`);
  };

  const remove = (ids: number[], text: string) =>
    arrange(async () => {
      await api.deletePages(book, ids);
      return { text, undo: () => api.restorePages(book, ids) };
    });

  // With an empty title, the page joins the chapter before it.
  const nameChapter = (page: Page, title: string) =>
    arrange(async () => {
      const latest = (await api.listPages(book)).find((p) => p.id === page.id)!;
      const write = async (html: string, chapter: string) => {
        await api.saveText(page.id, html);
        await api.setChapter(page.id, chapter);
        setRevisions((all) => ({ ...all, [page.id]: (all[page.id] ?? 0) + 1 }));
      };
      await write(withTitle(latest, title), "");
      return { text: title ? "Título do capítulo salvo." : "Capítulo juntado ao anterior.", undo: () => write(latest.html, latest.chapter) };
    });

  const move = (ids: number[], before: number) =>
    arrange(async () => {
      const back = after(list.find((p) => p.id === ids[ids.length - 1]));
      await api.movePages(book, ids, before);
      return { text: ids.length === 1 ? "Página movida." : "Capítulo movido.", undo: () => api.movePages(book, ids, back) };
    });

  const moveToBook = ({ ids, title, books }: NonNullable<typeof moving>, target: string) =>
    arrange(async () => {
      const back = after(list.find((p) => p.id === ids[ids.length - 1]));
      let to = Number(target);
      if (!to) {
        to = (await api.createBook(title)).id;
        const [blank] = await api.listPages(to);
        await api.movePages(to, ids);
        await api.deletePages(to, [blank.id]);
      } else await api.movePages(to, ids);
      const name = books.find((b) => b.id === to)?.title ?? title;
      return { text: `Movido para "${name || UNTITLED}".`, undo: () => api.movePages(book, ids, back) };
    });

  const onChapter = (action: ChapterAction, index: number) => {
    const { title, pages } = chapters[index];
    const ids = pages.map(({ page }) => page.id);
    const start = (i: number) => chapters[i]?.pages[0].page.id ?? 0;
    if (action === "rename") setNaming(pages[0].page);
    if (action === "join") nameChapter(pages[0].page, "");
    if (action === "up") move(ids, start(index - 1));
    if (action === "down") move(ids, start(index + 2));
    if (action === "delete") remove(ids, `"${title || "Início"}" foi excluído.`);
    if (action === "move")
      run(async () => setMoving({ ids, title: title || "Livro novo", books: (await api.listBooks()).filter((b) => b.id !== book) }));
  };

  const setAudio = useCallback(
    (id: number, file: File) =>
      run(async () => {
        const song = await api.setAudio(id, file);
        setPages((all) => all && all.map((p) => (p.id === id ? { ...p, ...song, songLast: p.songLast && !!p.audioFile } : p)));
        setChange(null);
        setMusic(true); // where the start and end of the song are chosen
      }),
    [run],
  );

  const removeAudio = useCallback(
    (id: number) =>
      run(async () => {
        await api.removeAudio(id);
        patch(id, { ...NO_SONG, songLast: false });
      }),
    [patch, run],
  );

  const setRange = (source: Page | null, range: SongRange) =>
    run(async () => {
      const change = { audioStart: range.start, audioEnd: range.end, audioLoop: range.loop };
      if (source) {
        await api.setRange(source.id, range);
        patch(source.id, change);
      } else {
        await api.setDefaultRange(book, range);
        setDefaultSong((song) => song && { ...song, ...change });
      }
    });

  const setPageMusic = useCallback(
    ({ id, silent, songEnds, songLast }: Page, change: Partial<PageMusic>) =>
      run(async () => {
        await api.setMusic(id, { silent, songEnds, songLast, ...change });
        patch(id, change);
      }),
    [patch, run],
  );
  const setSilent = (page: Page, silent: boolean) => setPageMusic(page, { silent });

  // Between a page and the next: either of them may be the one that says the song stops.
  const setGoesOn = async (page: Page, goesOn: boolean) => {
    const next = list[list.indexOf(page) + 1];
    if (page.songLast === goesOn) await setPageMusic(page, { songLast: !goesOn });
    if (goesOn && next?.songEnds) await setPageMusic(next, { songEnds: false });
  };

  const onPage = (action: PageAction, page: Page) => {
    const at = list.findIndex((p) => p.id === page.id);
    if (action === "insert") insertPage(after(page));
    if (action === "up") move([page.id], list[at - 1].id);
    if (action === "down") move([page.id], after(page, 2));
    if (action === "chapter") setNaming(page);
    if (action === "join") nameChapter(page, "");
    if (action === "delete") remove([page.id], `Página ${at + 1} excluída.`);
    if (action === "silence") setSilent(page, !page.silent);
    if (action === "music") setMusic(true);
  };
  // A stable function, so that typing on one page does not draw all the others again.
  const latestOnPage = useRef(onPage);
  useEffect(() => {
    latestOnPage.current = onPage;
  });
  const onAction = useCallback((action: PageAction, page: Page) => latestOnPage.current(action, page), []);

  const setDefault = (file: File) => run(async () => setDefaultSong(await api.setDefault(book, file)));
  const removeDefault = () =>
    run(async () => {
      await api.removeDefault(book);
      setDefaultSong(null);
    });
  // The song moves from the page to the book, and the page goes on playing it as the default.
  const makeDefault = (page: Page) =>
    run(async () => {
      setDefaultSong(await api.makeDefault(page.id));
      patch(page.id, { ...NO_SONG, songEnds: true, songLast: false });
    });

  const changeFormat = async (wanted: Format | null) => {
    const saved = await api.setFormat(book, wanted);
    setFormat({ now: saved.format, file: saved.fileFormat });
  };
  const saveFormat = (wanted: Format | null) =>
    run(async () => {
      const before = format.now;
      await changeFormat(wanted);
      setChange(before && { text: "Formato da página salvo.", undo: () => changeFormat(before) });
    });

  const importStory = (file: File) =>
    arrange(async () => {
      const { added } = await api.importPages(book, file);
      const { format, fileFormat } = await api.getBook(book); // a blank book takes that of the file
      setFormat({ now: format, file: fileFormat });
      setFresh(added[0].id);
      const count = added.length === 1 ? "1 página importada." : `${added.length} páginas importadas.`;
      return { text: `${file.name}: ${count}`, undo: () => api.deletePages(book, added.map((p) => p.id)) };
    });

  // Go to what was just added, once it is on the screen.
  useEffect(() => {
    // At once: a glide would be cut short by the cursor going to the page.
    if (fresh) document.getElementById(`page-${fresh}`)?.scrollIntoView();
  }, [fresh]);

  const openSounds = () => {
    if (!writing) return;
    if (!selectSoundWords(writing)) {
      setError("Selecione a palavra ou o trecho onde o som deve tocar.");
      return;
    }
    setError("");
    const { from, to } = writing.state.selection;
    setSounding({
      words: writing.state.doc.textBetween(from, to, " ").trim(),
      current: writing.isActive("sound") ? (writing.getAttributes("sound") as SoundMark) : null,
    });
  };

  const changeSound = (on: boolean) => {
    setPlaying(on);
    localStorage.setItem(SOUND_KEY, on ? "on" : "off");
  };

  const toggleSidebar = () => setSidebar(!(sidebar ?? matchMedia("(min-width: 1000px)").matches));

  return (
    <div className="app" data-sidebar={sidebar ?? "auto"} data-music={music} style={{ "--song": scene?.color } as React.CSSProperties}>
      <Sidebar
        title={title}
        onRename={() => setRenaming(true)}
        chapters={chapters}
        onChapter={onChapter}
        onNewChapter={() => setStartingChapter(true)}
        onDeletePage={(page) => onPage("delete", page)}
        scenes={scenes}
        currentId={current?.id}
        onNavigate={() => matchMedia("(max-width: 999px)").matches && setSidebar(false)}
      />
      <div className="scrim" onClick={() => setSidebar(false)} />

      <header className="topbar">
        <button className="icon-button" aria-label="Mostrar ou esconder as páginas" title="Páginas" onClick={toggleSidebar}>
          <PanelLeft size={20} />
        </button>
        {current && (
          <span className="where">
            Página {list.indexOf(current) + 1} de {list.length}
          </span>
        )}
        <span className="save" role="status">
          {saving ? <CloudUpload size={18} /> : <CloudCheck size={18} />}
          <span>{saving ? "Salvando…" : "Salvo"}</span>
        </span>
        <ModeButton />
        <Link href={readUrl(book)} className="pill">
          <BookOpen size={18} />
          <span>Ler</span>
        </Link>
        <FileButton icon={Upload} accept={api.IMPORT_TYPES} busyLabel="Lendo…" className="pill import" onFile={importStory}>
          Importar
        </FileButton>
        <button className="pill dark" onClick={addPage}>
          <FilePlus size={18} />
          <span>Nova página</span>
        </button>
        <button
          className="icon-button music-toggle"
          aria-label="Música"
          title="Música"
          aria-expanded={music}
          data-playing={(playing && !!scene?.song) || undefined}
          onClick={() => setMusic(!music)}
        >
          <Music size={20} />
        </button>
      </header>
      {/* The key makes it start over with each page: it would keep the state of the one before. */}
      <Toolbar key={writing?.instanceId} editor={writing} format={format.now} onSound={openSounds} onFormat={() => setFormatting(true)} />

      {error && <Notice alert text={error} onClose={() => setError("")} />}
      {change && !error && <Notice text={change.text} onUndo={() => undo(change)} onClose={() => setChange(null)} />}

      <main
        ref={sheets}
        className={format.now ? "on-paper" : undefined}
        data-enlarged={zoom > 1 || undefined}
        style={{ ...(format.now && paperStyle(format.now)), "--zoom": zoom } as React.CSSProperties}
      >
        {scenes.flatMap((s) =>
          s.pages.map(({ page, number }) => (
            <PageSheet
              key={page.id}
              page={page}
              number={number}
              color={s.color}
              art={s.art}
              last={number === list.length}
              runsOn={/^<p[^>]*data-continues/.test(list[number]?.html ?? "")}
              focused={page.id === fresh}
              awake={awake.has(page.id)}
              onLive={onLive}
              onEdge={onEdge}
              revision={revisions[page.id] ?? 0}
              onCurrent={setCurrentId}
              onText={changeText}
              onFocus={setWriting}
              onAudio={setAudio}
              onAction={onAction}
            />
          )),
        )}
        {pages && (
          <button className="add-page" onClick={() => insertPage(0)}>
            <FilePlus size={20} />
            Nova página
          </button>
        )}
      </main>
      <ZoomControl zoom={zoom} onChange={changeZoom} />

      {current && scene && (
        <MusicPanel
          open={music}
          scene={scene}
          current={current}
          previous={list[list.indexOf(current) - 1]}
          next={list[list.indexOf(current) + 1]}
          playing={playing}
          onPlaying={changeSound}
          onAudio={setAudio}
          onRemoveAudio={removeAudio}
          onRange={setRange}
          defaultSong={defaultSong}
          onSilent={setSilent}
          onSongEnds={(page) => setPageMusic(page, { songEnds: true })}
          onGoesOn={setGoesOn}
          onDefault={setDefault}
          onMakeDefault={(page) => (defaultSong ? setPromoting(page) : makeDefault(page))}
          onRemoveDefault={() => setRemovingDefault(true)}
          onClose={() => setMusic(false)}
          onError={setError}
        />
      )}
      {promoting && defaultSong && (
        <Dialog
          title="Trocar a música padrão?"
          text={`"${songName(promoting)}" entra no lugar de "${songName(defaultSong)}", que será apagada.`}
          action="Trocar"
          onConfirm={() => makeDefault(promoting)}
          onClose={() => setPromoting(null)}
        />
      )}
      {removingDefault && defaultSong && (
        <Dialog
          danger
          title="Tirar a música padrão?"
          text={`"${songName(defaultSong)}" será apagada, e as páginas sem música própria ficam em silêncio.`}
          action="Tirar música"
          onConfirm={removeDefault}
          onClose={() => setRemovingDefault(false)}
        />
      )}
      {formatting && <FormatDialog format={format.now} file={format.file} onSave={saveFormat} onClose={() => setFormatting(false)} />}
      {renaming && (
        <Dialog
          title="Título do livro"
          text="Aparece na capa, para quem abre a leitura."
          input={{ label: "Título", value: title }}
          action="Salvar"
          onConfirm={(name) =>
            run(async () => {
              await api.renameBook(book, name);
              setTitle(name);
            })
          }
          onClose={() => setRenaming(false)}
        />
      )}
      {naming && (
        <Dialog
          title={chapterTitle(naming) ? "Renomear capítulo" : "Começar capítulo aqui"}
          text="Fica no alto da página, e o capítulo vai dela até o começo do próximo."
          input={{ label: "Nome do capítulo", value: chapterTitle(naming) }}
          action="Salvar"
          onConfirm={(title) => nameChapter(naming, title)}
          onClose={() => setNaming(null)}
        />
      )}
      {sounding && writing && (
        <SoundDialog
          {...sounding}
          onUse={(mark) => writing.chain().focus().setMark("sound", mark).run()}
          onRemove={() => writing.chain().focus().unsetMark("sound").run()}
          onClose={() => setSounding(null)}
        />
      )}
      {startingChapter && (
        <Dialog
          title="Novo capítulo"
          text="Entra depois do capítulo em que você está."
          input={{ label: "Nome do capítulo", value: "" }}
          action="Criar capítulo"
          onConfirm={addChapter}
          onClose={() => setStartingChapter(false)}
        />
      )}
      {moving && (
        <Dialog
          title="Mover para outro livro"
          text="O capítulo vai para o fim do outro livro, com as músicas das páginas dele."
          options={{
            label: "Livro",
            choices: [...moving.books.map((b) => ({ value: String(b.id), label: b.title || UNTITLED })), { value: "0", label: "Criar um livro novo" }],
          }}
          action="Mover"
          onConfirm={(target) => moveToBook(moving, target)}
          onClose={() => setMoving(null)}
        />
      )}
    </div>
  );
}
