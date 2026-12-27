import { useEffect, useRef, useState } from "react";
import { X } from "lucide-react";
import { fontStack, naturalLine, NEW_FORMAT, type Format } from "@/lib/paper";

const CM = 72 / 2.54;

const PAPERS = [
  { label: "14 × 21 cm", width: 396.9, height: 595.3 },
  { label: "A5 (14,8 × 21 cm)", width: 419.5, height: 595.3 },
  { label: "16 × 23 cm", width: 453.5, height: 652 },
  { label: "A4 (21 × 29,7 cm)", width: 595.3, height: 841.9 },
  { label: "Carta (21,6 × 27,9 cm)", width: 612, height: 792 },
];
const FONTS = ["Literata", "Alegreya", "Atkinson Hyperlegible", "Garamond", "Times New Roman", "Georgia", "Book Antiqua", "Cambria", "Calibri", "Arial"];

const same = (a: Format, b: Format) => (Object.keys(a) as (keyof Format)[]).every((k) => k === "fixed" || a[k] === b[k]);
const near = (p: { width: number; height: number }, f: Format) => Math.abs(p.width - f.width) < 2 && Math.abs(p.height - f.height) < 2;
const cm = (points: number) => (points / CM).toLocaleString("pt-BR", { maximumFractionDigits: 1 });

type NumberProps = { label: string; value: number; min: number; max: number; step: number; onChange: (value: number) => void };

function NumberField({ label, value, min, max, step, onChange }: NumberProps) {
  return (
    <label>
      {label}
      <input
        type="number"
        required
        min={min}
        max={max}
        step="any"
        defaultValue={Number(value.toFixed(2))}
        onChange={(e) => e.target.value && onChange(e.target.valueAsNumber)}
        onKeyDown={(e) => {
          // With step="any", which takes the odd sizes of imported files, the arrows would go one by one.
          const by = { ArrowUp: step, ArrowDown: -step }[e.key];
          if (!by) return;
          e.preventDefault();
          const next = Math.min(max, Math.max(min, Number((e.currentTarget.valueAsNumber + by).toFixed(2))));
          e.currentTarget.value = String(next);
          onChange(next);
        }}
      />
    </label>
  );
}

type Props = {
  format: Format | null;
  file: Format | null; // the format of the imported file
  onSave: (format: Format | null) => void; // null: that of the file
  onClose: () => void;
};

export default function FormatDialog({ format, file, onSave, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [f, setF] = useState(format ?? NEW_FORMAT);
  const [start, setStart] = useState(0); // counts the returns to the file, to fill the fields again
  useEffect(() => dialog.current?.showModal(), []);

  const change = (part: Partial<Format>) => setF((all) => ({ ...all, ...part }));
  const times = f.exact ? f.exact / (f.size * naturalLine(f.font)) : f.line;
  // Lines of a fixed height would run into each other with larger letters.
  const letters = (part: Partial<Format>) => change({ line: Math.round(times * 100) / 100, exact: 0, ...part });
  const paper = PAPERS.findIndex((p) => near(p, f));
  const isFile = !!file && same(f, file);
  const fits = f.width - f.left - f.right >= 72 && f.height - f.top - f.bottom >= 72;

  return (
    <dialog ref={dialog} className="dialog format-dialog" aria-label="Formato da página" onClose={onClose}>
      <form
        key={start}
        onSubmit={(e) => {
          e.preventDefault();
          if (!fits) return;
          onSave(isFile ? null : { ...f, fixed: false });
          dialog.current?.close();
        }}
      >
        <div className="contents-head">
          <h2>Formato da página</h2>
          <button type="button" className="icon-button" aria-label="Fechar" onClick={() => dialog.current?.close()}>
            <X size={20} />
          </button>
        </div>
        <p>Vale para o livro todo. É assim que ele abre para quem lê.</p>

        <div className="format-fields">
          <label className="wide">
            Papel
            <select value={paper} onChange={(e) => change(e.target.value === "-1" ? {} : { width: PAPERS[+e.target.value].width, height: PAPERS[+e.target.value].height })}>
              {paper < 0 && <option value={-1}>{`${cm(f.width)} × ${cm(f.height)} cm`}</option>}
              {PAPERS.map((p, i) => (
                <option key={p.label} value={i}>
                  {p.label}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="wide">
            <legend>Margens (cm)</legend>
            {([["top", "Em cima"], ["bottom", "Embaixo"], ["left", "Esquerda"], ["right", "Direita"]] as const).map(([side, label]) => (
              <NumberField key={side} label={label} value={f[side] / CM} min={0} max={20} step={0.1} onChange={(v) => change({ [side]: v * CM })} />
            ))}
          </fieldset>
          <label className="wide">
            Fonte
            <select value={f.font || "Literata"} style={{ fontFamily: fontStack(f.font) }} onChange={(e) => letters({ font: e.target.value })}>
              {[...new Set([f.font, file?.font ?? "", ...FONTS])].filter(Boolean).map((name) => (
                <option key={name} style={{ fontFamily: fontStack(name) }}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="wide">
            <legend>Texto</legend>
            <NumberField label="Letra (pt)" value={f.size} min={6} max={48} step={0.5} onChange={(size) => letters({ size })} />
            <NumberField label="Entre linhas" value={times} min={0.7} max={4} step={0.05} onChange={(line) => letters({ line })} />
            <NumberField label="Recuo (cm)" value={f.indent / CM} min={-5} max={5} step={0.1} onChange={(v) => change({ indent: v * CM })} />
            <NumberField label="Entre parágrafos (pt)" value={f.after} min={0} max={100} step={1} onChange={(after) => change({ after })} />
          </fieldset>
          <label className="row wide">
            <span>Alinhar as duas margens</span>
            <input type="checkbox" role="switch" className="switch" checked={f.align === "justify"} onChange={(e) => change({ align: e.target.checked ? "justify" : "left" })} />
          </label>
        </div>

        {!fits && <p role="alert" className="sound-error">As margens não deixam espaço para o texto.</p>}
        {!isFile && file && <p>Fora do formato do arquivo, as linhas e as páginas quebram em outros lugares.</p>}
        <div className="dialog-actions">
          {file && !isFile && (
            <button
              type="button"
              className="pill"
              onClick={() => {
                setF(file);
                setStart(start + 1);
              }}
            >
              Usar o do arquivo
            </button>
          )}
          <button className="pill dark">Salvar</button>
        </div>
      </form>
    </dialog>
  );
}
