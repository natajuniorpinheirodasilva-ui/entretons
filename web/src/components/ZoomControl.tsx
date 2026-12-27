import { Minus, Plus } from "lucide-react";
import { PAGE_ZOOM } from "@/lib/usePageZoom";

export default function ZoomControl({ zoom, onChange }: { zoom: number; onChange: (by: -1 | 0 | 1) => void }) {
  const button = (by: -1 | 1, label: string, Icon: typeof Plus, disabled: boolean) => (
    // The cursor stays in the text.
    <button className="tool" aria-label={label} title={label} disabled={disabled} onMouseDown={(e) => e.preventDefault()} onClick={() => onChange(by)}>
      <Icon size={16} />
    </button>
  );
  return (
    <div className="zoom-control" role="group" aria-label="Zoom da página">
      {button(-1, "Diminuir a página (Ctrl -)", Minus, zoom <= PAGE_ZOOM.min)}
      <button className="zoom-value" title="Voltar a 100% (Ctrl 0)" aria-live="polite" onMouseDown={(e) => e.preventDefault()} onClick={() => onChange(0)}>
        {Math.round(zoom * 100)}%
      </button>
      {button(1, "Aumentar a página (Ctrl +)", Plus, zoom >= PAGE_ZOOM.max)}
    </div>
  );
}
