import { Minus, Plus } from "lucide-react";
import { FACES, SIZE, ZOOM, SPACINGS, THEMES, type Settings } from "@/lib/readingSettings";

type Props = {
  settings: Settings;
  layout: "original" | "screen" | null; // null when the book has no original
  onChange: (part: Partial<Settings>) => void;
};

export default function ReadingSettings({ settings, layout, onChange }: Props) {
  const { theme, face, size, spacing, justify, zoom, whole } = settings;
  const setZoom = (by: number) => onChange({ whole: false, zoom: Math.round((zoom + by) * 10) / 10 });
  const original = layout === "original";
  return (
    <div className="reading-settings" role="dialog" aria-label="Aparência do texto">
      {layout && (
        <div>
          <fieldset>
            <legend>Formato</legend>
            <label>
              <input type="radio" name="layout" checked={original} onChange={() => onChange({ layout: "original" })} />
              Original
            </label>
            <label>
              <input type="radio" name="layout" checked={!original} onChange={() => onChange({ layout: "screen" })} />
              Adaptado à tela
            </label>
          </fieldset>
          {!original && <p className="layout-note">As linhas e as páginas não quebram como no original.</p>}
        </div>
      )}
      {original && (
        <>
          <div className="size-row">
            <button className="pill" aria-label="Diminuir a página" disabled={zoom <= ZOOM.min} onClick={() => setZoom(-ZOOM.step)}>
              <Minus size={18} />
            </button>
            <span aria-live="polite">Página {Math.round(zoom * 100)}%</span>
            <button className="pill" aria-label="Aumentar a página" disabled={zoom >= ZOOM.max} onClick={() => setZoom(ZOOM.step)}>
              <Plus size={18} />
            </button>
          </div>
          <label className="row">
            <span>Página inteira na tela</span>
            <input type="checkbox" role="switch" className="switch" checked={whole} onChange={(e) => onChange({ whole: e.target.checked })} />
          </label>
        </>
      )}
      {!original && (
        <div className="size-row">
          <button className="pill" aria-label="Diminuir a letra" disabled={size <= SIZE.min} onClick={() => onChange({ size: size - SIZE.step })}>
            <Minus size={18} />
          </button>
          <span aria-live="polite">Letra {size}</span>
          <button className="pill" aria-label="Aumentar a letra" disabled={size >= SIZE.max} onClick={() => onChange({ size: size + SIZE.step })}>
            <Plus size={18} />
          </button>
        </div>
      )}

      <fieldset className="themes">
        <legend>Cor da página</legend>
        {THEMES.map((t) => (
          <label key={t.value} className="reader" data-theme={t.value}>
            <input type="radio" name="theme" checked={theme === t.value} onChange={() => onChange({ theme: t.value })} />
            {t.label}
          </label>
        ))}
      </fieldset>

      {!original && (
        <>
          <fieldset>
            <legend>Fonte</legend>
            {FACES.map((f) => (
              <label key={f.value} style={{ fontFamily: f.family }}>
                <input type="radio" name="face" checked={face === f.value} onChange={() => onChange({ face: f.value })} />
                {f.label}
              </label>
            ))}
          </fieldset>

          <fieldset>
            <legend>Espaço entre linhas</legend>
            {SPACINGS.map((s) => (
              <label key={s.value}>
                <input type="radio" name="spacing" checked={spacing === s.value} onChange={() => onChange({ spacing: s.value })} />
                {s.label}
              </label>
            ))}
          </fieldset>

          <label className="row">
            <span>Alinhar as duas margens</span>
            <input type="checkbox" role="switch" className="switch" checked={justify} onChange={(e) => onChange({ justify: e.target.checked })} />
          </label>
        </>
      )}
    </div>
  );
}
