import { Ellipsis } from "lucide-react";
import { useId, useRef } from "react";

// A browser popover: it shows above everything, whatever box the button is in, and closes by itself.
export default function Menu({ label, children }: { label: string; children: React.ReactNode }) {
  const id = useId();
  const button = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);

  const position = (e: React.ToggleEvent) => {
    if (e.newState !== "open") return;
    const at = button.current!.getBoundingClientRect();
    const { style, offsetWidth: width, offsetHeight: height } = list.current!;
    style.left = `${Math.max(8, Math.min(at.right - width, innerWidth - width - 8))}px`;
    style.top = `${at.bottom + 4 + height > innerHeight - 8 ? Math.max(8, at.top - height - 4) : at.bottom + 4}px`;
  };

  return (
    <>
      <button ref={button} type="button" className="icon-button" aria-label={label} title={label} popoverTarget={id}>
        <Ellipsis size={20} />
      </button>
      {/* Hidden, not removed: a file input must outlive the menu to receive the chosen file. */}
      <div ref={list} id={id} popover="auto" className="menu-list" onToggle={position} onClick={() => list.current?.hidePopover()}>
        {children}
      </div>
    </>
  );
}
