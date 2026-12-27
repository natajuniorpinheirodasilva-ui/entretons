import type { Format } from "./paper";

export type Song = {
  audioFile: string;
  audioName: string;
  audioStart: number; // seconds
  audioEnd: number; // seconds, 0: until the song ends
  audioLoop: boolean;
};

export type Page = Song & {
  id: number;
  html: string; // the formatted text, always cleaned by the API (api/richtext.go)
  text: string; // the same without formatting
  chapter: string; // name of the chapter that starts on this page, if given by hand or by an import
  silent: boolean; // no music on this page only
  songEnds: boolean; // the song of the pages before stops here
  songLast: boolean; // the song playing here stops after this page
};

const MAX_AUDIO_BYTES = 199 * 1024 * 1024; // the API takes 200 MB, form overhead included

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await fetch(path, { cache: "no-store", ...init });
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error((data as { detail?: string }).detail || `Erro ${r.status}. A API está rodando?`);
  return data as T;
}

export type Book = {
  id: number;
  title: string;
  touched: number; // when it was last written, in milliseconds
  letters: number; // how much text it has
  hasMusic: boolean;
  coverAt: number; // when its cover image was chosen, 0 for none
  format: Format | null; // null when nobody said how its pages look
  fileFormat: Format | null; // that of the file it was imported from
};

const post = <T>(path: string, body: unknown = {}) =>
  request<T>(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

export const listBooks = () => request<Book[]>("/api/books");
export const getBook = (book: number) => request<Book>(`/api/books/${book}`);
export const createBook = (title: string) => post<Book>("/api/books", { title });
export const renameBook = (book: number, title: string) => put(`/api/books/${book}`, { title });
export const setFormat = (book: number, format: Format | null) =>
  request<Book>(`/api/books/${book}/format`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(format) });
export const setCover = (book: number, image: Blob) => request<Book>(`/api/books/${book}/cover`, { method: "PUT", body: image });
export const removeCover = (book: number) => request<Book>(`/api/books/${book}/cover`, { method: "DELETE" });
export const listDeletedBooks = () => request<Book[]>("/api/books?deleted=1");
export const eraseBook = (book: number) => post(`/api/books/${book}/erase`);
// What is deleted can come back for 30 days.
export const deleteBook = (book: number) => request(`/api/books/${book}`, { method: "DELETE" });
export const restoreBook = (book: number) => post(`/api/books/${book}/restore`);

export const listPages = (book: number) => request<Page[]>(`/api/books/${book}/pages`);
// `before` is the page that will follow, 0 for the end of the book.
export const createPage = (book: number, before = 0, html = "") => post<Page>(`/api/books/${book}/pages`, { before, html });
// Also brings pages from another book.
export const movePages = (book: number, ids: number[], before = 0) => post(`/api/books/${book}/pages/move`, { ids, before });
export const deletePages = (book: number, ids: number[]) => post(`/api/books/${book}/pages/delete`, { ids });
export const restorePages = (book: number, ids: number[]) => post(`/api/books/${book}/pages/restore`, { ids });

export const saveText = (id: number, html: string, keepalive = false) =>
  request(`/api/pages/${id}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ html }),
    keepalive,
  });

function uploadSong<T = Song>(path: string, file: File, method = "PUT") {
  if (file.size >= MAX_AUDIO_BYTES) throw new Error("O áudio precisa ter menos de 200 MB.");
  const body = new FormData();
  body.append("file", file);
  return request<T>(path, { method, body });
}

// Sound effects, shared by all books. The words of a page say where each one plays.
export type Sound = { id: number; name: string; audioFile: string; volume: number };
export const listSounds = () => request<Sound[]>("/api/sounds");
export const addSound = async (file: File) => uploadSong<Sound>("/api/sounds", file, "POST");
export const setSoundVolume = (id: number, volume: number) => put(`/api/sounds/${id}`, { volume });
export const deleteSound = (id: number) => request(`/api/sounds/${id}`, { method: "DELETE" });
export const audioUrl = (file: string) => `/api/audio/${file}`;

export const setAudio = async (id: number, file: File) => uploadSong(`/api/pages/${id}/audio`, file);

// The default song of a book plays on its pages where nothing else does.
const defaultOf = (book: number) => `/api/books/${book}/default-song`;
export const getDefault = (book: number) => request<Song | null>(defaultOf(book));
export const setDefault = async (book: number, file: File) => uploadSong(defaultOf(book), file);
export const setDefaultRange = (book: number, range: SongRange) => put(`${defaultOf(book)}/range`, range);
export const removeDefault = (book: number) => request(defaultOf(book), { method: "DELETE" });
export const makeDefault = (id: number) => request<Song>(`/api/pages/${id}/audio/make-default`, { method: "POST" });

export type PageMusic = Pick<Page, "silent" | "songEnds" | "songLast">;
export const setMusic = (id: number, music: PageMusic) => put(`/api/pages/${id}/music`, music);

export const AUDIO_TYPES = "audio/*,.mp3,.wav,.ogg,.opus,.m4a,.aac,.flac,.webm";
export const IMPORT_TYPES = ".docx,.doc,.pdf,.odt,.rtf,.epub,.txt,.md,.markdown,.html,.htm";
const MAX_IMPORT_BYTES = 99 * 1024 * 1024; // the API takes 100 MB, form overhead included

async function uploadDocument<T>(path: string, file: File) {
  if (file.size >= MAX_IMPORT_BYTES) throw new Error("O arquivo precisa ter menos de 100 MB.");
  const body = new FormData();
  body.append("file", file);
  return request<T>(path, { method: "POST", body });
}

export const importBook = (file: File) => uploadDocument<Book>("/api/books/import", file);
export const importPages = (book: number, file: File) => uploadDocument<{ added: Page[] }>(`/api/books/${book}/import`, file);

const put = (path: string, body: unknown) =>
  request(path, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

export type SongRange = { start: number; end: number; loop: boolean };

export const setRange = (id: number, range: SongRange) =>
  put(`/api/pages/${id}/audio/range`, range);

export const setChapter = (id: number, title: string) => put(`/api/pages/${id}/chapter`, { title });

export const removeAudio = (id: number) => request(`/api/pages/${id}/audio`, { method: "DELETE" });
