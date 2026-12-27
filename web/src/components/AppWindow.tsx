"use client";

import { X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useMode } from "@/lib/mode";

// The app opened from the desktop, in a window of its own: see api/window_windows.go. In a browser this does nothing.
type Host = { postMessage: (text: "asking" | "quit" | "background" | "light" | "dark") => void };
type HostWindow = Window & {
  chrome?: { webview?: Host };
  entretons?: { ask: () => void; quit: () => void };
};
const host = () => (window as HostWindow).chrome?.webview;

async function quit() {
  window.dispatchEvent(new Event("pagehide")); // the editor saves what it has not yet
  await fetch("/api/books").catch(() => null); // answered after that
  host()?.postMessage("quit");
}

export default function AppWindow() {
  const [asking, setAsking] = useState(false);
  const [mode] = useMode();

  useEffect(() => {
    if (!host()) return;
    (window as HostWindow).entretons = {
      ask: () => {
        host()?.postMessage("asking");
        setAsking(true);
      },
      quit,
    };
  }, []);

  // The title bar follows the colours of the app.
  useEffect(() => host()?.postMessage(mode), [mode]);

  return asking && <CloseDialog onClose={() => setAsking(false)} />;
}

function CloseDialog({ onClose }: { onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const main = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    dialog.current?.showModal();
    main.current?.focus(); // and not the first button, which cancels
  }, []);
  return (
    <dialog ref={dialog} className="dialog close-dialog" aria-labelledby="close-title" onClose={onClose}>
      <div className="contents-head">
        <h2 id="close-title">Fechar o Entretons?</h2>
        <button className="icon-button" aria-label="Cancelar" title="Cancelar" onClick={() => dialog.current?.close()}>
          <X size={20} />
        </button>
      </div>
      <p>Em segundo plano, a música continua. Para voltar, clique no ícone perto do relógio.</p>
      <div className="dialog-actions">
        <button
          className="pill"
          onClick={() => {
            dialog.current?.close();
            host()?.postMessage("background");
          }}
        >
          Deixar em segundo plano
        </button>
        <button ref={main} className="pill dark" onClick={quit}>
          Fechar aplicativo
        </button>
      </div>
    </dialog>
  );
}
