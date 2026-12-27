"use client";

import { ALargeSmall, ArrowLeft, BookOpen, List, Pause, Play, Volume2, VolumeX, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import * as api from "@/lib/api";
import type { Page, Song, Sound } from "@/lib/api";
import { toChapters } from "@/lib/chapters";
import { editUrl, loadPlace, readingTime, savePlace, UNTITLED, useBookId, type Place } from "@/lib/library";
import { sheetSize, type Format } from "@/lib/paper";
import { SIZE, useReadingSettings, ZOOM } from "@/lib/readingSettings";
import { songName, toScenes } from "@/lib/scenes";
import { useSceneMusic } from "@/lib/useSceneMusic";
import { useSoundEffects } from "@/lib/useSoundEffects";
import { useZoomGestures } from "@/lib/useZoomGestures";
import { BookCover } from "./Cover";
import Notice from "./Notice";
import ReadingPages from "./ReadingPages";
import ReadingSettings from "./ReadingSettings";

const NO_SOUNDS: Sound[] = [];

// The words of a sound that was deleted go back to being plain text: there is nothing to click for.
const withoutLostSounds = (html: string, sounds: Sound[]) =>
  html.replace(/<span data-sound="(\d+)"[^>]*>(.*?)<\/span>/gs, (all, id, words) => (sounds.some((s) => s.id === Number(id)) ? all : words));

export default function Reader() {
  const id = useBookId();
  const [book, setBook] = useState<{ pages: Page[]; title: string; coverAt: number; song: Song | null; sounds: Sound[]; format: Format | null } | null>(null);
  const [saved, setSaved] = useState<Place | null>(null); // where the last reading stopped
  const [start, setStart] = useState<Place | null>(null); // null while the cover is showing
  const [visit, setVisit] = useState(0); // counts the jumps to a chapter
  const [pageId, setPageId] = useState<number | null>(null);
  const [playing, setPlaying] = useState(false);
  const [open, setOpen] = useState<"contents" | "settings" | "volume" | null>(null);
  const [settings, changeSettings] = useReadingSettings();
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([api.listPages(id), api.getDefault(id), api.getBook(id), api.listSounds()]).then(
      ([stored, song, { title, coverAt, format }, sounds]) => {
        const pages = stored.map((p) => ({ ...p, html: withoutLostSounds(p.html, sounds) }));
        setBook({ pages, song, title, coverAt, sounds, format });
        const place = loadPlace(id);
        const at = pages.findIndex((p) => p.id === place?.page);
        setSaved(place && (at > 0 || (at === 0 && place.offset > 0)) ? place : null);
        if (title) document.title = title;
      },
      (e: Error) => setError(e.message),
    );
  }, [id]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(null);
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [open]);

  const pages = book?.pages ?? [];
  const defaultSong = book?.song ?? null;
  const scenes = toScenes(pages, defaultSong);
  const sceneOf = (id: number | null) => scenes.find((s) => s.pages.some(({ page }) => page.id === id));
  const scene = start ? sceneOf(pageId) : sceneOf(saved?.page ?? null) ?? scenes[0];
  const { sounding } = useSceneMusic({ scene, defaultSong, playing, volume: settings.music, onError: setError });
  const effects = useSoundEffects({ sounds: book?.sounds ?? NO_SOUNDS, playing, volume: settings.effects, onError: setError });
  const hasMusic = scenes.some((s) => s.song);
  const hasEffects = pages.some((p) => p.html.includes("data-sound"));
  const quiet = (!hasMusic || settings.music === 0) && (!hasEffects || settings.effects === 0);
  const chapters = toChapters(pages).filter((c) => c.pages.some(({ page }) => page.text.trim()));
  const chapter = chapters.findIndex((c) => c.pages.some(({ page }) => page.id === pageId));

  const format = book?.format ?? null;
  // Letters of the original under 11 pixels, as on a phone, are not for reading.
  const small = () => {
    const sheet = sheetSize(format!);
    return (sheet.letter * window.innerWidth) / sheet.width < 11;
  };
  const layout = !format ? null : settings.layout !== "auto" ? settings.layout : small() ? "screen" : "original";

  // The same as the buttons in "Aparência do texto": the page of the original, the letters when adapted.
  useZoomGestures((by) => {
    const { zoom, size } = settings;
    const within = ({ min, max }: { min: number; max: number }, value: number) => Math.min(max, Math.max(min, value));
    if (!start) return;
    if (layout === "original") changeSettings({ whole: false, zoom: by ? within(ZOOM, Math.round((zoom + by * ZOOM.step) * 10) / 10) : 1 });
    else changeSettings({ size: by ? within(SIZE, size + by * SIZE.step) : SIZE.usual });
  });

  const onPlace = useCallback(
    (place: Place, progress: number) => {
      setPageId(place.page);
      savePlace(id, { ...place, progress });
    },
    [id],
  );

  // Runs inside the click, which is what lets the browser play the first song.
  const begin = (place: Place, music: boolean) => {
    setPageId(place.page);
    setPlaying(music);
    setStart(place);
  };

  const look = { "--song": scene?.color } as React.CSSProperties;

  if (!start) {
    const title = book?.title || UNTITLED;
    const beginning = { page: chapters[0]?.pages[0].page.id, offset: 0 };
    return (
      <div className="reader opening-screen" data-theme={settings.theme} style={look}>
        <Link href="/" className="ghost to-library">
          <ArrowLeft size={18} />
          Biblioteca
        </Link>
        {error && <p role="alert">{error}</p>}
        {book && chapters.length === 0 && (
          <>
            <p>Este livro ainda não tem texto.</p>
            <Link href={editUrl(id)} className="pill dark">
              Escrever
            </Link>
          </>
        )}
        {chapters.length > 0 && (
          <>
            <h1>
              <BookCover id={id} title={title} coverAt={book?.coverAt ?? 0} />
            </h1>
            <p>{readingTime(pages.reduce((n, p) => n + p.text.length, 0))}</p>
            <button className="pill dark start" onClick={() => begin(saved ?? beginning, true)} autoFocus>
              <BookOpen size={20} />
              {saved ? "Continuar lendo" : "Começar a ler"}
            </button>
            {hasMusic && (
              <button className="ghost" onClick={() => begin(saved ?? beginning, false)}>
                <VolumeX size={18} />
                Ler sem música
              </button>
            )}
            {saved && (
              <button className="ghost" onClick={() => begin(beginning, true)}>
                Ler desde o começo
              </button>
            )}
          </>
        )}
      </div>
    );
  }

  return (
    <div className="reader reading-screen" data-theme={settings.theme} style={look}>
      <header className="reader-bar">
        <div>
          <Link href="/" className="icon-button" aria-label="Voltar à biblioteca" title="Biblioteca">
            <ArrowLeft size={20} />
          </Link>
          {chapters.length > 1 && (
            <button className="icon-button" aria-label="Capítulos" title="Capítulos" aria-expanded={open === "contents"} onClick={() => setOpen("contents")}>
              <List size={20} />
            </button>
          )}
        </div>
        <span className="running-title">{chapters[chapter]?.title || book?.title}</span>
        <div>
          {(hasMusic || hasEffects) && (
            <button className="icon-button" aria-label="Volume" title="Volume" aria-expanded={open === "volume"} onClick={() => setOpen(open === "volume" ? null : "volume")}>
              {quiet ? <VolumeX size={20} /> : <Volume2 size={20} />}
            </button>
          )}
          {hasMusic && (
            <button
              className="icon-button pause"
              aria-label={playing ? "Pausar música" : "Tocar música"}
              title={playing ? `Pausar música${sounding ? `: ${songName(sounding)}` : ""}` : "Tocar música"}
              onClick={() => setPlaying(!playing)}
            >
              {playing ? <Pause size={18} fill="currentColor" /> : <Play size={18} fill="currentColor" />}
            </button>
          )}
          <button
            className="icon-button"
            aria-label="Aparência do texto"
            title="Aparência do texto"
            aria-expanded={open === "settings"}
            onClick={() => setOpen(open === "settings" ? null : "settings")}
          >
            <ALargeSmall size={22} />
          </button>
        </div>
      </header>

      {error && <Notice alert text={error} onClose={() => setError("")} />}

      <ReadingPages key={visit} chapters={chapters} scenes={scenes} start={start} settings={settings} format={format} original={layout === "original"} keys={open === null} onPlace={onPlace} onEffects={effects.keepOnly} onEffect={effects.toggle} />

      {open && <div className="reader-scrim" data-dim={open === "contents" || undefined} onClick={() => setOpen(null)} />}
      {open === "settings" && <ReadingSettings settings={settings} layout={layout} onChange={changeSettings} />}
      {open === "volume" && (
        <div className="reading-settings reader-volume" role="dialog" aria-label="Volume">
          {hasMusic && <Volume label="Música" value={settings.music} onChange={(music) => changeSettings({ music })} />}
          {hasEffects && <Volume label="Efeitos" value={settings.effects} onChange={(effects) => changeSettings({ effects })} />}
        </div>
      )}
      {open === "contents" && (
        <nav className="contents" aria-label="Capítulos">
          <div className="contents-head">
            <h2>Capítulos</h2>
            <button className="icon-button" aria-label="Fechar" onClick={() => setOpen(null)} autoFocus>
              <X size={20} />
            </button>
          </div>
          <ol>
            {chapters.map((c, i) => {
              const first = c.pages.find(({ page }) => page.text.trim())!.page.id;
              return (
                <li key={first}>
                  <button
                    aria-current={i === chapter ? "true" : undefined}
                    onClick={() => {
                      setStart({ page: first, offset: 0 });
                      setVisit(visit + 1);
                      setOpen(null);
                    }}
                  >
                    {c.title || "Início"}
                  </button>
                </li>
              );
            })}
          </ol>
        </nav>
      )}
    </div>
  );
}

function Volume({ label, value, onChange }: { label: string; value: number; onChange: (value: number) => void }) {
  return (
    <label>
      <span>{label}</span>
      <input
        type="range"
        min={0}
        max={1}
        step={0.01}
        value={value}
        style={{ "--fill": `${value * 100}%` } as React.CSSProperties}
        onChange={(e) => onChange(Number(e.target.value))}
      />
      <output>{Math.round(value * 100)}%</output>
    </label>
  );
}
