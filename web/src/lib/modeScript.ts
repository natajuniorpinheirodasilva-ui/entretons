export const MODE_KEY = "book:mode";

// Runs before the first paint, in layout.tsx, so that a dark screen never starts white. Until the person
// chooses, the app is as the system is.
export const modeScript = `(() => {
  const system = matchMedia("(prefers-color-scheme: dark)");
  const apply = () => {
    let mode;
    try { mode = localStorage.getItem("${MODE_KEY}"); } catch {}
    document.documentElement.dataset.mode = mode === "dark" || mode === "light" ? mode : system.matches ? "dark" : "light";
  };
  apply();
  system.addEventListener("change", apply);
  addEventListener("storage", apply);
})()`;
