// 121 -> "2:01", 121.5 -> "2:01.5"
export function formatTime(seconds: number) {
  const tenths = Math.round(seconds * 10);
  const s = (tenths % 600) / 10;
  const minutes = Math.floor(tenths / 600);
  return `${minutes}:${s < 10 ? "0" : ""}${s}`;
}

// "2:01", "121" and "1:02:03" -> seconds. null when it is not a time.
export function parseTime(text: string): number | null {
  const parts = text.trim().replace(",", ".").split(":");
  if (parts.length > 3 || !parts.every((p, i) => (i < parts.length - 1 ? /^\d+$/ : /^\d+(\.\d+)?$/).test(p))) return null;
  if (parts.slice(1).some((p) => Number(p) >= 60)) return null;
  return parts.reduce((total, p) => total * 60 + Number(p), 0);
}
