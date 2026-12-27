import type { Page, Song } from "./api";

// One colour per song, in the order they appear. All hold white icons and text.
const COLORS = ["#1c7f55", "#cf3a3f", "#3b5bdb", "#a8620a", "#8440b0", "#0b7a86"];

export const DEFAULT_LOOK = { color: "#48536b", art: 4 };

// A scene is a run of pages that sound the same.
export type Scene = {
  song: Song | null; // what plays, if anything
  source: Page | null; // the page the song was added to, null for the default song
  color: string | undefined;
  art: number; // picks the cover
  silent: boolean; // music turned off on purpose
  pages: { page: Page; number: number }[];
};

type Sound = Omit<Scene, "pages" | "silent">;

export function toScenes(pages: Page[], defaultSong: Song | null): Scene[] {
  const quiet: Sound = { song: null, source: null, color: undefined, art: 0 };
  const fallback: Sound = defaultSong ? { ...quiet, song: defaultSong, ...DEFAULT_LOOK } : quiet;
  const scenes: Scene[] = [];
  let sound = fallback;
  let last: { sound: Sound; silent: boolean } | null = null;
  let songs = 0;
  pages.forEach((page, i) => {
    if (page.audioFile) {
      sound = { song: page, source: page, color: COLORS[songs % COLORS.length], art: songs };
      songs++;
    } else if (page.songEnds) sound = fallback;
    if (!last || last.sound !== sound || last.silent !== page.silent) {
      scenes.push({ ...(page.silent ? quiet : sound), silent: page.silent, pages: [] });
      last = { sound, silent: page.silent };
    }
    scenes[scenes.length - 1].pages.push({ page, number: i + 1 });
    if (page.songLast) sound = fallback;
  });
  return scenes;
}

export const songName = (song: Song) => song.audioName.replace(/\.[^.]+$/, "");

export function pageSpan(scene: Scene) {
  const first = scene.pages[0].number;
  const last = scene.pages[scene.pages.length - 1].number;
  return first === last ? `Página ${first}` : `Páginas ${first} a ${last}`;
}

export function goToPage(id: number) {
  const page = document.getElementById(`page-${id}`);
  if (!page) return;
  // A long glide would pass through, and start, every song on the way.
  const near = Math.abs(page.getBoundingClientRect().top) < 2 * window.innerHeight;
  const smooth = near && !matchMedia("(prefers-reduced-motion: reduce)").matches;
  page.scrollIntoView({ block: "start", behavior: smooth ? "smooth" : "auto" });
}
