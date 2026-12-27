import { useSyncExternalStore } from "react";
import { MODE_KEY } from "./modeScript";
import { followMode } from "./readingSettings";

export type Mode = "light" | "dark";

const current = (): Mode => (document.documentElement.dataset.mode === "dark" ? "dark" : "light");

function subscribe(onChange: () => void) {
  const observer = new MutationObserver(onChange);
  observer.observe(document.documentElement, { attributeFilter: ["data-mode"] });
  return () => observer.disconnect();
}

function setMode(mode: Mode) {
  localStorage.setItem(MODE_KEY, mode);
  document.documentElement.dataset.mode = mode;
  followMode(mode);
}

export function useMode() {
  return [useSyncExternalStore(subscribe, current, () => "light" as Mode), setMode] as const;
}
