import { useCallback, useLayoutEffect, useState } from "react";

export const THEMES = [
  { value: "light", label: "Claro" },
  { value: "sepia", label: "Sépia" },
  { value: "gray", label: "Cinza" },
  { value: "dark", label: "Noite" },
] as const;

export const FACES = [
  { value: "literata", label: "Literata", family: "var(--font-literata)" },
  { value: "alegreya", label: "Alegreya", family: "var(--font-alegreya)" },
  { value: "atkinson", label: "Atkinson", family: "var(--font-atkinson)" }, // drawn for people with low vision
] as const;

export const SPACINGS = [
  { value: 1.45, label: "Junto" },
  { value: 1.65, label: "Médio" },
  { value: 1.9, label: "Solto" },
] as const;

export const SIZE = { min: 15, max: 34, step: 1, usual: 20 };

export const ZOOM = { min: 0.6, max: 2, step: 0.1 };

export type Settings = {
  layout: "auto" | "original" | "screen"; // auto: the original, unless its letters are too small for this screen
  zoom: number; // of the original pages
  whole: boolean; // the original page fits in the screen
  theme: (typeof THEMES)[number]["value"];
  face: (typeof FACES)[number]["value"];
  size: number;
  spacing: number;
  justify: boolean;
  music: number; // volumes, 0 to 1
  effects: number;
};

const KEY = "book:reading-settings";
const DEFAULTS: Settings = { layout: "auto", zoom: 1, whole: false, theme: "light", face: "literata", size: SIZE.usual, spacing: 1.65, justify: false, music: 1, effects: 1 };

function load(): Settings {
  const defaults: Settings = { ...DEFAULTS, theme: document.documentElement.dataset.mode === "dark" ? "dark" : "light" };
  try {
    const saved = { ...defaults, ...JSON.parse(localStorage.getItem(KEY) ?? "{}") } as Settings;
    const known =
      THEMES.some((t) => t.value === saved.theme) &&
      FACES.some((f) => f.value === saved.face) &&
      ["auto", "original", "screen"].includes(saved.layout) &&
      saved.zoom >= ZOOM.min &&
      saved.zoom <= ZOOM.max &&
      SPACINGS.some((s) => s.value === saved.spacing) &&
      saved.size >= SIZE.min &&
      saved.size <= SIZE.max &&
      [saved.music, saved.effects].every((v) => v >= 0 && v <= 1);
    return known ? saved : defaults;
  } catch {
    return defaults;
  }
}

// The book gets light or dark together with the app, unless it is in another colour.
export function followMode(mode: "light" | "dark") {
  const settings = load();
  if (settings.theme === "light" || settings.theme === "dark") localStorage.setItem(KEY, JSON.stringify({ ...settings, theme: mode }));
}

// How this person likes to read, remembered in the browser.
export function useReadingSettings() {
  const [settings, setSettings] = useState(DEFAULTS);
  // The server does not know the choice, so it can only be read after the first render.
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useLayoutEffect(() => setSettings(load()), []);
  const change = useCallback((part: Partial<Settings>) => {
    setSettings((all) => {
      const next = { ...all, ...part };
      localStorage.setItem(KEY, JSON.stringify(next));
      return next;
    });
  }, []);
  return [settings, change] as const;
}
