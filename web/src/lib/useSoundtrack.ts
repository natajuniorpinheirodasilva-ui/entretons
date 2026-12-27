import { useCallback, useEffect, useRef } from "react";
import type { SongRange } from "./api";

const FADE_MS = 1200;
const STEP_MS = 50;

type Track = { audio: HTMLAudioElement; timer?: ReturnType<typeof setInterval> };

function fade(track: Track, to: number, onDone?: () => void) {
  clearInterval(track.timer);
  const step = STEP_MS / FADE_MS;
  track.timer = setInterval(() => {
    const { audio } = track;
    const left = to - audio.volume;
    if (Math.abs(left) <= step) {
      audio.volume = to;
      clearInterval(track.timer);
      onDone?.();
    } else {
      audio.volume += Math.sign(left) * step;
    }
  }, STEP_MS);
}

type Options = {
  src: string | null;
  range: SongRange; // the part of the song that plays
  playing: boolean;
  volume: number; // 0 to 1
  onTime: (seconds: number, duration: number) => void;
  onFinish: () => void; // a song that does not repeat reached its end
  onError: (message: string) => void;
};

// Plays the chosen part of `src` while `playing`, crossfading whenever `src` changes. Returns a function to seek.
// Pausing and resuming the same song continues from where it stopped.
export function useSoundtrack({ src, range, playing, volume, onTime, onFinish, onError }: Options) {
  const tracks = useRef(new Map<string, Track>());
  const lastSrc = useRef<string | null>(null);
  const latest = useRef({ range, volume });

  // Declared first so the effects below already see the new values.
  useEffect(() => {
    latest.current = { range, volume };
  }, [range, volume]);

  useEffect(() => {
    if (!src) return;
    let track = tracks.current.get(src);
    if (!track) {
      const audio = new Audio(src);
      audio.preload = "metadata";
      audio.volume = 0;
      track = { audio };
      tracks.current.set(src, track);
    }
    const current = track;
    const { audio } = track;
    const report = () => onTime(audio.currentTime, Number.isFinite(audio.duration) ? audio.duration : 0);
    audio.addEventListener("loadedmetadata", report);
    audio.addEventListener("timeupdate", report);
    if (audio.readyState > 0) report();
    const stopReporting = () => {
      audio.removeEventListener("loadedmetadata", report);
      audio.removeEventListener("timeupdate", report);
    };
    if (!playing) return stopReporting;

    const { start, end } = latest.current.range;
    const finished = audio.ended || (end > 0 && audio.currentTime >= end);
    if (lastSrc.current !== src || finished) audio.currentTime = start;
    lastSrc.current = src;

    const forgetGesture = () => {
      document.removeEventListener("click", play);
      document.removeEventListener("keydown", play);
    };
    const play = () => {
      forgetGesture();
      audio.play().catch((e: Error) => {
        // Browsers keep a page silent until the person first clicks or types: start then.
        if (e.name === "NotAllowedError") {
          document.addEventListener("click", play, { once: true });
          document.addEventListener("keydown", play, { once: true });
          return;
        }
        // AbortError only means the page changed before the song started.
        if (e.name !== "AbortError") onError("Não foi possível tocar a música desta página.");
      });
    };
    const finish = () => {
      const { start, loop } = latest.current.range;
      if (loop) {
        audio.currentTime = start;
        play();
      } else {
        audio.pause();
        onFinish();
      }
    };
    audio.addEventListener("ended", finish);
    // timeupdate fires only about 4 times a second, too coarse to stop on time.
    const watch = setInterval(() => {
      const { end } = latest.current.range;
      if (end > 0 && audio.currentTime >= end && !audio.paused) finish();
    }, 40);
    play();
    fade(current, latest.current.volume);
    return () => {
      stopReporting();
      forgetGesture();
      clearInterval(watch);
      audio.removeEventListener("ended", finish);
      fade(current, 0, () => audio.pause());
    };
  }, [src, playing, onTime, onFinish, onError]);

  useEffect(() => {
    const track = src && playing ? tracks.current.get(src) : undefined;
    if (!track) return;
    clearInterval(track.timer);
    track.audio.volume = volume;
    // Only a volume change may cut a fade short, not a song change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [volume]);

  return useCallback(
    (seconds: number) => {
      const track = src ? tracks.current.get(src) : undefined;
      if (!track) return;
      lastSrc.current = src;
      track.audio.currentTime = seconds;
      // A song that already played once and stopped starts again.
      if (playing && track.audio.paused) track.audio.play().catch(() => {});
    },
    [src, playing],
  );
}
