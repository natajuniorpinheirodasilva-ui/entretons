import { useCallback, useMemo, useState } from "react";
import type { Song } from "./api";
import type { Scene } from "./scenes";
import { useSoundtrack } from "./useSoundtrack";

const audioUrl = (song: Song | null | undefined) => (song ? `/api/audio/${song.audioFile}` : null);

type Options = {
  scene: Scene | undefined;
  defaultSong: Song | null;
  playing: boolean;
  volume: number;
  onError: (message: string) => void;
};

// Plays the music of the scene being read. A song that plays once gives way to the default song
// when it finishes, until the reader leaves its pages.
export function useSceneMusic({ scene, defaultSong, playing, volume, onError }: Options) {
  const [time, setTime] = useState({ src: "", seconds: 0, duration: 0 });
  const song = scene?.song ?? null;
  const sceneSrc = audioUrl(song);
  const [finished, setFinished] = useState(false);
  const [lastSrc, setLastSrc] = useState(sceneSrc);
  if (lastSrc !== sceneSrc) {
    setLastSrc(sceneSrc);
    setFinished(false);
  }
  const gaveWay = finished && !!scene?.source && !!defaultSong && !song?.audioLoop;
  const sounding = gaveWay ? defaultSong : song;

  const src = audioUrl(sounding);
  const { audioStart: start = 0, audioEnd: end = 0, audioLoop: loop = true } = sounding ?? {};
  const range = useMemo(() => ({ start, end, loop }), [start, end, loop]);
  const onTime = useCallback((seconds: number, duration: number) => setTime({ src: src ?? "", seconds, duration }), [src]);
  const onFinish = useCallback(() => setFinished(true), []);
  const seek = useSoundtrack({ src, range, playing, volume, onTime, onFinish, onError });
  const { seconds, duration } = time.src === sceneSrc ? time : { seconds: 0, duration: 0 };

  // Moves within the scene's song, bringing it back if it had given way to the default.
  const goTo = (to: number) => {
    setFinished(false);
    if (gaveWay) return;
    seek(to);
    setTime({ src: src ?? "", seconds: to, duration });
  };

  return { sounding, gaveWay, seconds, duration, goTo };
}
