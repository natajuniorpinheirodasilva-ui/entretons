import { LoaderCircle, type LucideIcon } from "lucide-react";
import { useState } from "react";

type Props = {
  icon: LucideIcon;
  children: React.ReactNode;
  busyLabel: string;
  accept: string;
  className?: string;
  onFile: (file: File) => Promise<void>;
};

export default function FileButton({ icon: Icon, children, busyLabel, accept, className = "", onFile }: Props) {
  const [busy, setBusy] = useState(false);

  async function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const input = e.target;
    const file = input.files?.[0];
    if (!file) return;
    setBusy(true);
    await onFile(file);
    setBusy(false);
    input.value = ""; // so the same file can be picked again
  }

  return (
    <label className={`file ${className}`} aria-busy={busy}>
      {busy ? <LoaderCircle className="spin" size={18} /> : <Icon size={18} />}
      <span>{busy ? busyLabel : children}</span>
      <input type="file" accept={accept} onChange={pick} disabled={busy} />
    </label>
  );
}
