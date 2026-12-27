import { useCallback, useEffect, useRef } from "react";
import { audioUrl, type Sound } from "./api";
import type { Cue } from "./flow";

const FADE_MS = 500;

function fadeOut(audio: HTMLAudioElement) {
  const from = audio.volume;
  const start = performance.now();
  const timer = setInterval(() => {
    const left = 1 - (performance.now() - start) / FADE_MS;
    if (left > 0) {
      audio.volume = from * left;
      return;
    }
    clearInterval(timer);
    audio.pause();
  }, 40);
}

function show(cue: Cue, on: boolean) {
  cue.words[0].setAttribute("aria-pressed", String(on));
  for (const piece of cue.words) piece.toggleAttribute("data-playing", on);
}

type Options = { sounds: Sound[]; playing: boolean; volume: number; onError: (message: string) => void };
type Playing = { cue: Cue; audio: HTMLAudioElement; own: number }; // own: the volume of the sound itself

// Plays the sound effects the reader clicks on. A second click stops one.
export function useSoundEffects({ sounds, playing, volume, onError }: Options) {
  const on = useRef(new Map<HTMLElement, Playing>()); // by the first words of each effect
  const latestVolume = useRef(volume);

  useEffect(() => {
    latestVolume.current = volume;
    for (const { audio, own } of on.current.values()) audio.volume = volume * own;
  }, [volume]);

  const stop = useCallback(({ cue, audio }: Playing) => {
    on.current.delete(cue.words[0]);
    show(cue, false);
    fadeOut(audio);
  }, []);

  // Pausing the music asks for silence. An effect clicked after that still plays.
  useEffect(() => {
    if (!playing) on.current.forEach(stop);
  }, [playing, stop]);

  useEffect(() => {
    const all = on.current;
    return () => {
      for (const { audio } of all.values()) audio.pause();
      all.clear();
    };
  }, []);

  const toggle = useCallback(
    (cue: Cue) => {
      const key = cue.words[0];
      const current = on.current.get(key);
      if (current) return stop(current);
      const sound = sounds.find((s) => s.id === cue.sound);
      if (!sound) return;
      const audio = new Audio(audioUrl(sound.audioFile));
      audio.volume = latestVolume.current * sound.volume;
      audio.loop = cue.loop;
      const over = () => {
        if (on.current.get(key)?.audio !== audio) return false; // already stopped
        on.current.delete(key);
        show(cue, false);
        return true;
      };
      audio.addEventListener("ended", over);
      on.current.set(key, { cue, audio, own: sound.volume });
      show(cue, true);
      audio.play().catch(() => over() && onError("Não deu para tocar este som."));
    },
    [sounds, stop, onError],
  );

  // A repeating effect ends when its words leave the screen. The others play to their end.
  const keepOnly = useCallback(
    (cues: Cue[]) => {
      for (const effect of [...on.current.values()])
        if (effect.cue.loop && !cues.some((c) => c.words[0] === effect.cue.words[0])) stop(effect);
    },
    [stop],
  );

  return { toggle, keepOnly };
}
