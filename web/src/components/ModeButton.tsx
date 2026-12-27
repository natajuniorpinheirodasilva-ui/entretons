import { Moon, Sun } from "lucide-react";
import { useMode } from "@/lib/mode";

export default function ModeButton() {
  const [mode, setMode] = useMode();
  const next = mode === "dark" ? "light" : "dark";
  const label = next === "dark" ? "Modo escuro" : "Modo claro";
  return (
    <button className="icon-button" aria-label={label} title={label} onClick={() => setMode(next)}>
      {next === "dark" ? <Moon size={20} /> : <Sun size={20} />}
    </button>
  );
}
