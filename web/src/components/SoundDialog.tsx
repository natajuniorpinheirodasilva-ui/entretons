import { Check, Pause, Play, Trash2, Upload, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import * as api from "@/lib/api";
import type { Sound } from "@/lib/api";
import type { SoundMark } from "@/lib/soundMark";
import Dialog from "./Dialog";
import FileButton from "./FileButton";

type Props = {
  words: string; // where the effect goes
  current: SoundMark | null; // the one already there
  onUse: (mark: SoundMark) => void;
  onRemove: () => void;
  onClose: () => void;
};

export default function SoundDialog({ words, current, onUse, onRemove, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const audio = useRef<HTMLAudioElement | null>(null);
  const [sounds, setSounds] = useState<Sound[] | null>(null);
  const [chosen, setChosen] = useState(current?.sound ?? 0);
  const [loop, setLoop] = useState(current?.loop ?? false);
  const [listening, setListening] = useState(0); // the sound being previewed
  const [deleting, setDeleting] = useState<Sound | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    dialog.current?.showModal();
    api.listSounds().then(setSounds, (e: Error) => setError(e.message));
    return () => audio.current?.pause();
  }, []);

  const run = async (action: () => Promise<void>) => {
    try {
      await action();
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const listen = (sound: Sound) => {
    audio.current?.pause();
    if (listening === sound.id) {
      setListening(0);
      return;
    }
    const preview = new Audio(api.audioUrl(sound.audioFile));
    preview.volume = sound.volume;
    preview.addEventListener("ended", () => setListening(0));
    audio.current = preview;
    setListening(sound.id);
    preview.play().catch(() => {
      if (audio.current !== preview) return; // another one was chosen meanwhile
      setListening(0);
      setError("Não deu para tocar este som.");
    });
  };

  const add = (file: File) =>
    run(async () => {
      const sound = await api.addSound(file);
      setSounds((all) => [sound, ...(all ?? [])]);
      setChosen(sound.id);
      listen(sound);
    });

  const setVolume = (sound: Sound, volume: number) => {
    setSounds((all) => all && all.map((s) => (s.id === sound.id ? { ...s, volume } : s)));
    if (listening === sound.id && audio.current) audio.current.volume = volume;
  };

  const known = sounds?.some((s) => s.id === chosen);

  return (
    <dialog ref={dialog} className="dialog sound-dialog" aria-label="Efeito sonoro" onClose={(e) => e.target === e.currentTarget && onClose()}>
      <div className="contents-head">
        <h2>Efeito sonoro</h2>
        <button className="icon-button" aria-label="Fechar" onClick={() => dialog.current?.close()}>
          <X size={20} />
        </button>
      </div>
      <p className="sound-words">Toca quando o leitor clica em “{words.length > 90 ? `${words.slice(0, 90)}…` : words}”</p>

      {error && <p role="alert" className="sound-error">{error}</p>}
      {sounds?.length === 0 && <p>Você ainda não tem sons. Envie um arquivo, como uma porta batendo ou chuva. Ele fica guardado para usar em todos os livros.</p>}
      <ul className="sounds">
        {sounds?.map((sound) => (
          <li key={sound.id} data-chosen={sound.id === chosen || undefined}>
            <button
              className="icon-button"
              aria-label={listening === sound.id ? `Parar ${sound.name}` : `Ouvir ${sound.name}`}
              onClick={() => listen(sound)}
            >
              {listening === sound.id ? <Pause size={18} fill="currentColor" /> : <Play size={18} fill="currentColor" />}
            </button>
            <button className="sound-name" aria-pressed={sound.id === chosen} onClick={() => setChosen(sound.id)}>
              <span>{sound.name}</span>
              {sound.id === chosen && <Check size={18} />}
            </button>
            <input
              type="range"
              aria-label={`Volume de ${sound.name}`}
              title="Volume"
              min={0}
              max={1}
              step={0.01}
              value={sound.volume}
              style={{ "--fill": `${sound.volume * 100}%` } as React.CSSProperties}
              onChange={(e) => setVolume(sound, Number(e.target.value))}
              onPointerUp={() => run(async () => void (await api.setSoundVolume(sound.id, sound.volume)))}
              onKeyUp={() => run(async () => void (await api.setSoundVolume(sound.id, sound.volume)))}
            />
            <button className="icon-button" aria-label={`Excluir ${sound.name}`} title="Excluir som" onClick={() => setDeleting(sound)}>
              <Trash2 size={18} />
            </button>
          </li>
        ))}
      </ul>
      <FileButton icon={Upload} accept={api.AUDIO_TYPES} busyLabel="Enviando…" className="pill" onFile={add}>
        Enviar som
      </FileButton>

      <fieldset className="sound-mode">
        <legend>Como tocar</legend>
        <label>
          <input type="radio" name="loop" checked={!loop} onChange={() => setLoop(false)} />
          <span>
            Uma vez
            <small>Porta, trovão, espada</small>
          </span>
        </label>
        <label>
          <input type="radio" name="loop" checked={loop} onChange={() => setLoop(true)} />
          <span>
            Repetindo
            <small>Chuva, fogueira: para com outro clique ou quando o trecho sai da tela</small>
          </span>
        </label>
      </fieldset>

      <div className="dialog-actions">
        {current && (
          <button
            className="pill"
            onClick={() => {
              onRemove();
              dialog.current?.close();
            }}
          >
            Tirar efeito
          </button>
        )}
        <button
          className="pill dark"
          disabled={!known}
          onClick={() => {
            onUse({ sound: chosen, loop });
            dialog.current?.close();
          }}
        >
          Usar este som
        </button>
      </div>

      {deleting && (
        <Dialog
          danger
          title="Excluir este som?"
          text={`"${deleting.name}" deixa de tocar em todos os livros. Não dá para voltar atrás.`}
          action="Excluir som"
          onConfirm={() =>
            run(async () => {
              if (listening === deleting.id) listen(deleting);
              await api.deleteSound(deleting.id);
              setSounds((all) => all && all.filter((s) => s.id !== deleting.id));
            })
          }
          onClose={() => setDeleting(null)}
        />
      )}
    </dialog>
  );
}
