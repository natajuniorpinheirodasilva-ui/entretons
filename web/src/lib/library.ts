import { useSearchParams } from "next/navigation";

export const UNTITLED = "Livro sem título";
export const readUrl = (book: number) => `/ler?livro=${book}`;
export const editUrl = (book: number) => `/editar?livro=${book}`;

// The book named in the address, 0 when there is none.
export const useBookId = () => Number(useSearchParams().get("livro")) || 0;

const minutes = (letters: number) => Math.max(1, Math.round(letters / 1250)); // 220 words

export function readingTime(letters: number) {
  const all = minutes(letters);
  const hours = Math.floor(all / 60);
  if (!hours) return `${all} min de leitura`;
  return `${hours} h${all % 60 ? ` ${all % 60} min` : ""} de leitura`;
}

// A place in the book: letters from the start of one of the writer's pages. Negative when the
// screen starts a little before that page does.
export type Place = { page: number; offset: number };
type SavedPlace = Place & { progress: number };

const placeKey = (book: number) => `book:reading-place:${book}`;

export function savePlace(book: number, place: SavedPlace) {
  localStorage.setItem(placeKey(book), JSON.stringify(place));
}

export function loadPlace(book: number): SavedPlace | null {
  try {
    return JSON.parse(localStorage.getItem(placeKey(book)) ?? "null");
  } catch {
    return null;
  }
}
