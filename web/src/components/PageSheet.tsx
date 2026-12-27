"use client";

import type { Editor } from "@tiptap/react";
import { memo } from "react";
import { ArrowDown, ArrowUp, BookMarked, BookX, FilePlus, Music, Trash2, Volume2, VolumeX } from "lucide-react";
import { AUDIO_TYPES, type Page } from "@/lib/api";
import { chapterTitle } from "@/lib/chapters";
import { songName } from "@/lib/scenes";
import { useCurrentPage } from "@/lib/useCurrentPage";
import type { Edge } from "@/lib/usePageFlow";
import Cover from "./Cover";
import FileButton from "./FileButton";
import Menu from "./Menu";
import PageText from "./PageText";

export type PageAction = "insert" | "up" | "down" | "chapter" | "join" | "delete" | "silence" | "music";

type Props = {
  page: Page;
  number: number;
  last: boolean;
  runsOn: boolean; // its last paragraph goes on in the next page
  focused: boolean;
  awake: boolean; // see PageText
  revision: number; // changes when the text was changed outside its editor
  color: string | undefined;
  art: number;
  onCurrent: (id: number) => void;
  onText: (id: number, html: string, text: string) => void;
  onFocus: (editor: Editor) => void;
  onLive: (id: number, editor: Editor | null) => void;
  onEdge: (id: number, edge: Edge) => boolean;
  onAudio: (id: number, file: File) => Promise<void>;
  onAction: (action: PageAction, page: Page) => void;
};

// Memoized: an imported novel has hundreds of pages and only one changes per keystroke.
export default memo(function PageSheet(props: Props) {
  const { page, number, color, art, onCurrent } = props;
  const sheet = useCurrentPage(page.id, onCurrent);
  const act = (action: PageAction) => () => props.onAction(action, page);
  const title = chapterTitle(page);

  return (
    <section
      ref={sheet}
      id={`page-${page.id}`}
      className="sheet"
      data-runs-on={props.runsOn || undefined}
      aria-label={`Página ${number}`}
    >
      <div className="sheet-head">
        {page.silent ? (
          <button className="ghost" title="Voltar a tocar música nesta página" onClick={act("silence")}>
            <VolumeX size={18} />
            Sem música
          </button>
        ) : page.audioFile ? (
          <button className="song-chip" title="Ajustar a música" onClick={act("music")}>
            <Cover color={color} art={art} size={24} />
            <span className="song">{songName(page)}</span>
          </button>
        ) : (
          <FileButton icon={Music} accept={AUDIO_TYPES} busyLabel="Enviando…" className="ghost" onFile={(file) => props.onAudio(page.id, file)}>
            Música
          </FileButton>
        )}
        <div className="sheet-actions">
          <button className="icon-button" aria-label={`Excluir página ${number}`} title="Excluir página" onClick={act("delete")}>
            <Trash2 size={18} />
          </button>
          <Menu label={`Opções da página ${number}`}>
            <button onClick={act("insert")}>
              <FilePlus size={18} />
              Nova página depois desta
            </button>
            <button onClick={act("up")} disabled={number === 1}>
              <ArrowUp size={18} />
              Mover para cima
            </button>
            <button onClick={act("down")} disabled={props.last}>
              <ArrowDown size={18} />
              Mover para baixo
            </button>
            <button onClick={act("chapter")}>
              <BookMarked size={18} />
              {title ? "Renomear capítulo" : "Começar capítulo aqui"}
            </button>
            {title && number > 1 && (
              <button onClick={act("join")}>
                <BookX size={18} />
                Juntar ao capítulo anterior
              </button>
            )}
            <button onClick={act("silence")}>
              {page.silent ? <Volume2 size={18} /> : <VolumeX size={18} />}
              {page.silent ? "Tocar música nesta página" : "Desligar música nesta página"}
            </button>
          </Menu>
        </div>
      </div>
      <PageText key={props.revision} id={page.id} html={page.html} number={number} focused={props.focused} awake={props.awake} onText={props.onText} onFocus={props.onFocus} onCurrent={onCurrent} onLive={props.onLive} onEdge={props.onEdge} />
      <span className="sheet-folio" aria-hidden="true">
        {number}
      </span>
    </section>
  );
});
