import { CircleAlert, CircleCheck, X } from "lucide-react";

type Props = { text: string; alert?: boolean; onUndo?: () => void; onClose: () => void };

export default function Notice({ text, alert, onUndo, onClose }: Props) {
  return (
    <div className="notice" role={alert ? "alert" : "status"}>
      {alert ? <CircleAlert size={20} /> : <CircleCheck size={20} />}
      <span>{text}</span>
      {onUndo && (
        <button className="undo" onClick={onUndo}>
          Desfazer
        </button>
      )}
      <button className="icon-button" aria-label="Fechar aviso" onClick={onClose}>
        <X size={18} />
      </button>
    </div>
  );
}
