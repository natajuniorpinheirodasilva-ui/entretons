import { useEffect, useRef } from "react";

// Reports the page when it crosses the middle of the screen. Give the ref to the page's element.
export function useCurrentPage(id: number, onCurrent: (id: number) => void) {
  const sheet = useRef<HTMLElement>(null);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => entry.isIntersecting && onCurrent(id), {
      rootMargin: "-50% 0px -50% 0px",
    });
    observer.observe(sheet.current!);
    return () => observer.disconnect();
  }, [id, onCurrent]);
  return sheet;
}
