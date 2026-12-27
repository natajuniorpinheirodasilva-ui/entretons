import { useEffect, useId, useRef } from "react";

type Props = {
  title: string;
  text?: string;
  action: string;
  danger?: boolean;
  input?: { label: string; value: string }; // asks for a text, given to onConfirm
  options?: { label: string; choices: { value: string; label: string }[] }; // asks for one of them
  onConfirm: (value: string) => void;
  onClose: () => void;
};

export default function Dialog({ title, text, action, danger, input, options, onConfirm, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => dialog.current?.showModal(), []);

  return (
    <dialog ref={dialog} className="dialog" aria-labelledby={id} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onConfirm(String(new FormData(e.currentTarget).get("value") ?? "").trim());
          dialog.current?.close();
        }}
      >
        <h2 id={id}>{title}</h2>
        {text && <p>{text}</p>}
        {input && (
          <label className="field">
            {input.label}
            <input name="value" defaultValue={input.value} maxLength={120} required autoFocus autoComplete="off" />
          </label>
        )}
        {options && (
          <label className="field">
            {options.label}
            <select name="value" autoFocus>
              {options.choices.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </select>
          </label>
        )}
        <div className="dialog-actions">
          <button type="button" className="pill" onClick={() => dialog.current?.close()}>
            Cancelar
          </button>
          <button className={danger ? "pill danger" : "pill dark"}>{action}</button>
        </div>
      </form>
    </dialog>
  );
}
