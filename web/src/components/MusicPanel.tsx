import { ArrowLeftRight, Music, Music2, Play, Repeat, Star, Timer, Undo2, Volume2, VolumeX, X } from "lucide-react";
import { useState } from "react";
import { AUDIO_TYPES, type Page, type Song, type SongRange } from "@/lib/api";
import { DEFAULT_LOOK, pageSpan, songName, type Scene } from "@/lib/scenes";
import { formatTime, parseTime } from "@/lib/time";
import { useSceneMusic } from "@/lib/useSceneMusic";
import Cover from "./Cover";
import FileButton from "./FileButton";

type Props = {
  open: boolean;
  scene: Scene;
  current: Page;
  previous: Page | undefined;
  next: Page | undefined;
  defaultSong: Song | null;
  playing: boolean;
  onPlaying: (playing: boolean) => void;
  onAudio: (id: number, file: File) => Promise<void>;
  onRemoveAudio: (id: number) => void;
  onRange: (source: Page | null, range: SongRange) => void; // null: the default song
  onSilent: (page: Page, silent: boolean) => void;
  onSongEnds: (page: Page) => void;
  onGoesOn: (page: Page, goesOn: boolean) => void; // whether its song plays on the next page too
  onDefault: (file: File) => Promise<void>;
  onMakeDefault: (page: Page) => void;
  onRemoveDefault: () => void;
  onClose: () => void;
  onError: (message: string) => void;
};

const fill = (value: number, max: number) =>
  ({ "--fill": `${max > 0 ? Math.min(value / max, 1) * 100 : 0}%` }) as React.CSSProperties;

// Always mounted, since it plays the music even while closed.
export default function MusicPanel(props: Props) {
  const { open, scene, current, previous, next, defaultSong, playing, onPlaying, onError } = props;
  const { song, source } = scene;
  const goesOn = !current.songLast && !next?.songEnds;
  const stopped = current.songEnds || !!previous?.songLast; // the song before did not come to this page
  const [volume, setVolume] = useState(1);
  const { gaveWay, seconds, duration, goTo } = useSceneMusic({ scene, defaultSong, playing, volume, onError });

  return (
    <aside className="panel" aria-label="Música" hidden={!open}>
      <div className="panel-head">
        <h2>Música</h2>
        <button className="icon-button" aria-label="Fechar painel de música" onClick={props.onClose}>
          <X size={20} />
        </button>
      </div>

      <label className="row">
        {playing ? <Volume2 size={20} /> : <VolumeX size={20} />}
        <span>Som</span>
        <input type="checkbox" role="switch" className="switch" checked={playing} onChange={(e) => onPlaying(e.target.checked)} />
      </label>
      <label className="row">
        <span>Volume</span>
        <input
          type="range"
          className="volume"
          min={0}
          max={1}
          step={0.01}
          value={volume}
          style={fill(volume, 1)}
          onChange={(e) => setVolume(Number(e.target.value))}
        />
      </label>

      <section className="panel-section">
        <label className="row">
          <span>Música nesta página</span>
          <input
            type="checkbox"
            role="switch"
            className="switch"
            checked={!current.silent}
            onChange={(e) => props.onSilent(current, !e.target.checked)}
          />
        </label>
        {source && !current.silent && !next?.audioFile && (
          <>
            <label className="row">
              <span>Continuar nas próximas páginas</span>
              <input type="checkbox" role="switch" className="switch" checked={goesOn} onChange={(e) => props.onGoesOn(current, e.target.checked)} />
            </label>
            {!goesOn && (
              <p className="panel-note">{defaultSong ? "Na próxima página volta a música padrão." : "A música para no fim desta página."}</p>
            )}
          </>
        )}
        {current.silent ? (
          <p className="panel-note">Esta página fica em silêncio. A música volta na próxima.</p>
        ) : song ? (
          <>
            <SongEditor
              key={song.audioFile}
              song={song}
              scene={scene}
              note={gaveWay ? "Já tocou. Agora toca a música padrão." : source ? pageSpan(scene) : "Música padrão"}
              seconds={seconds}
              duration={duration}
              onSeek={goTo}
              onListen={() => {
                goTo(song.audioStart);
                onPlaying(true);
              }}
              onRange={(r) => props.onRange(source, r)}
            />
            <div className="panel-actions">
              {source?.id !== current.id && (
                <FileButton icon={Music} accept={AUDIO_TYPES} busyLabel="Enviando…" onFile={(file) => props.onAudio(current.id, file)}>
                  Outra música a partir daqui
                </FileButton>
              )}
              {source && source.id !== current.id && (
                <button onClick={() => props.onSongEnds(current)}>
                  <Undo2 size={18} />
                  {defaultSong ? "Voltar à música padrão aqui" : "Parar a música aqui"}
                </button>
              )}
              {source && (
                <>
                  <button onClick={() => props.onMakeDefault(source)}>
                    <Star size={18} />
                    Usar como música padrão
                  </button>
                  <FileButton icon={ArrowLeftRight} accept={AUDIO_TYPES} busyLabel="Enviando…" onFile={(file) => props.onAudio(source.id, file)}>
                    Trocar música
                  </FileButton>
                  <button onClick={() => props.onRemoveAudio(source.id)}>
                    <Music2 size={18} />
                    Tirar música
                  </button>
                </>
              )}
            </div>
          </>
        ) : (
          <div className="panel-empty">
            <p className="panel-note">Ainda sem música. A que você adicionar aqui continua nas páginas seguintes.</p>
            <FileButton icon={Music} accept={AUDIO_TYPES} busyLabel="Enviando…" className="pill dark" onFile={(file) => props.onAudio(current.id, file)}>
              Adicionar música
            </FileButton>
          </div>
        )}
        {previous && stopped && !current.audioFile && !current.silent && (
          <div className="panel-actions">
            <button onClick={() => props.onGoesOn(previous, true)}>
              <Repeat size={18} />
              Continuar a música anterior
            </button>
          </div>
        )}
      </section>

      <section className="panel-section">
        <h3>Música padrão</h3>
        <p className="panel-note">Toca nas páginas em que nenhuma outra música toca.</p>
        {defaultSong && (song !== defaultSong || current.silent) && (
          <div className="track">
            <Cover {...DEFAULT_LOOK} size={40} />
            <div>
              <strong>{songName(defaultSong)}</strong>
            </div>
          </div>
        )}
        <div className="panel-actions">
          <FileButton icon={defaultSong ? ArrowLeftRight : Star} accept={AUDIO_TYPES} busyLabel="Enviando…" onFile={props.onDefault}>
            {defaultSong ? "Trocar música padrão" : "Escolher música padrão"}
          </FileButton>
          {defaultSong && (
            <button onClick={props.onRemoveDefault}>
              <Music2 size={18} />
              Tirar música padrão
            </button>
          )}
        </div>
      </section>
    </aside>
  );
}

type SongEditorProps = {
  song: Song;
  scene: Scene;
  note: string;
  seconds: number;
  duration: number; // 0 while unknown
  onSeek: (seconds: number) => void;
  onListen: () => void;
  onRange: (range: SongRange) => void;
};

function SongEditor({ song, scene, note, seconds, duration, onSeek, onListen, onRange }: SongEditorProps) {
  const { audioStart: start, audioEnd: end, audioLoop: loop } = song;
  const tooLate = `A música só vai até ${formatTime(Math.floor(duration))}.`;

  return (
    <div className="panel-song">
      <div className="track">
        <Cover color={scene.color} art={scene.art} size={48} />
        <div>
          <strong className="now">{songName(song)}</strong>
          <span>{note}</span>
        </div>
      </div>

      <div className="timeline">
        <input
          type="range"
          aria-label="Posição na música"
          min={0}
          max={duration || 1}
          step={0.1}
          value={seconds}
          disabled={!duration}
          style={fill(seconds, duration)}
          onChange={(e) => onSeek(Number(e.target.value))}
        />
        <div>
          <span>{formatTime(Math.floor(seconds))}</span>
          <span>{formatTime(Math.floor(duration))}</span>
        </div>
      </div>

      <TimeField
        label="Começa em"
        value={start}
        empty="0:00"
        now={seconds}
        check={(t) => (duration && t >= duration ? tooLate : end && t >= end ? "Precisa vir antes do fim." : "")}
        onSave={(t) => {
          onRange({ start: t, end, loop });
          onSeek(t);
        }}
      />
      <TimeField
        label="Termina em"
        value={end}
        empty="Fim da música"
        now={seconds}
        check={(t) => (t && t <= start ? "Precisa vir depois do início." : duration && t > duration ? tooLate : "")}
        onSave={(t) => onRange({ start, end: t, loop })}
      />
      <label className="row">
        <span>Repetir</span>
        <input
          type="checkbox"
          role="switch"
          className="switch"
          checked={loop}
          onChange={(e) => onRange({ start, end, loop: e.target.checked })}
        />
      </label>
      <button className="pill listen" onClick={onListen}>
        <Play size={16} fill="currentColor" />
        Ouvir do começo
      </button>
    </div>
  );
}

type TimeFieldProps = {
  label: string;
  value: number;
  empty: string; // what a value of 0 means
  now: number;
  check: (seconds: number) => string; // the problem with a time, if any
  onSave: (seconds: number) => void;
};

function TimeField({ label, value, empty, now, check, onSave }: TimeFieldProps) {
  const [draft, setDraft] = useState<string | null>(null); // null while not editing
  const [problem, setProblem] = useState("");

  const save = (text: string) => {
    const seconds = text.trim() === "" ? 0 : parseTime(text);
    const wrong = seconds === null ? "Escreva como 2:01." : check(seconds);
    setProblem(wrong);
    if (wrong || seconds === null) return setDraft(text);
    setDraft(null);
    if (seconds !== value) onSave(seconds);
  };

  return (
    <div className="time-field">
      <label>
        <span>{label}</span>
        <input
          inputMode="numeric"
          autoComplete="off"
          placeholder={empty}
          value={draft ?? (value ? formatTime(value) : "")}
          aria-invalid={!!problem}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={() => draft !== null && save(draft)}
          onKeyDown={(e) => e.key === "Enter" && save(draft ?? e.currentTarget.value)}
        />
      </label>
      <button
        className="icon-button"
        aria-label={`${label}: usar o momento atual`}
        title="Usar o momento atual"
        onClick={() => save(formatTime(now))}
      >
        <Timer size={18} />
      </button>
      {problem && <p role="alert">{problem}</p>}
    </div>
  );
}
