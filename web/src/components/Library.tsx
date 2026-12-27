"use client";

import { BookPlus, ImageOff, ImagePlus, PenLine, Pencil, Trash2, Undo2, Upload } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import * as api from "@/lib/api";
import type { Book } from "@/lib/api";
import { coverImage } from "@/lib/coverImage";
import { editUrl, loadPlace, readingTime, readUrl, UNTITLED } from "@/lib/library";
import { BookCover } from "./Cover";
import Dialog from "./Dialog";
import FileButton from "./FileButton";
import Menu from "./Menu";
import ModeButton from "./ModeButton";
import Notice from "./Notice";

function status(book: Book) {
  if (!book.letters) return "Em branco";
  const progress = loadPlace(book.id)?.progress ?? 0;
  if (progress >= 0.995) return "Lido";
  return progress >= 0.01 ? `${Math.round(progress * 100)}% lido` : readingTime(book.letters);
}

export default function Library() {
  const router = useRouter();
  const [books, setBooks] = useState<Book[] | null>(null);
  const [error, setError] = useState("");
  const [creating, setCreating] = useState(false);
  const [renaming, setRenaming] = useState<Book | null>(null);
  const [deleting, setDeleting] = useState<Book | null>(null); // waiting for confirmation
  const [erasing, setErasing] = useState<Book | null>(null); // the same, for good
  const [deleted, setDeleted] = useState<Book | null>(null); // just now
  const [trash, setTrash] = useState<Book[]>([]); // can still come back

  const run = async (action: () => Promise<unknown>) => {
    try {
      await action();
      const [kept, gone] = await Promise.all([api.listBooks(), api.listDeletedBooks()]);
      setBooks(kept);
      setTrash(gone);
      setError("");
    } catch (e) {
      setError((e as Error).message);
    }
  };

  useEffect(() => {
    Promise.all([api.listBooks(), api.listDeletedBooks()]).then(
      ([kept, gone]) => {
        setBooks(kept);
        setTrash(gone);
      },
      (e: Error) => setError(e.message),
    );
  }, []);

  const importBook = async (file: File) => {
    try {
      router.push(editUrl((await api.importBook(file)).id));
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const restore = (book: Book) =>
    run(async () => {
      await api.restoreBook(book.id);
      setDeleted(null);
    });

  const add = (
    <>
      <FileButton icon={Upload} accept={api.IMPORT_TYPES} busyLabel="Lendo…" className="pill" onFile={importBook}>
        Importar livro
      </FileButton>
      <button className="pill dark" onClick={() => setCreating(true)}>
        <BookPlus size={18} />
        Novo livro
      </button>
    </>
  );

  return (
    <div className="library">
      <header>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src="/icon.svg" alt="" width={36} height={36} />
        <h1>Entretons</h1>
        <ModeButton />
        {books && books.length > 0 && add}
      </header>

      {books?.length === 0 && (
        <div className="library-empty">
          <p>Sua estante está vazia. Traga uma história pronta, em Word, PDF ou EPUB, ou comece uma nova.</p>
          <div>{add}</div>
        </div>
      )}

      <ul className="shelf">
        {books?.map((book) => {
          const title = book.title || UNTITLED;
          return (
            <li key={book.id}>
              <Link href={book.letters ? readUrl(book.id) : editUrl(book.id)} aria-label={book.letters ? `Ler ${title}` : `Escrever ${title}`}>
                <BookCover id={book.id} title={title} coverAt={book.coverAt} />
              </Link>
              <div className="shelf-text">
                <h2>{title}</h2>
                <p>{status(book)}</p>
              </div>
              <div className="shelf-actions">
                <Link href={editUrl(book.id)} className="pill">
                  <PenLine size={16} />
                  Editar
                </Link>
                <Menu label={`Opções de ${title}`}>
                  <button onClick={() => setRenaming(book)}>
                    <Pencil size={18} />
                    Mudar título
                  </button>
                  <FileButton
                    icon={ImagePlus}
                    accept="image/*"
                    busyLabel="Enviando…"
                    onFile={(file) => run(async () => api.setCover(book.id, await coverImage(file)))}
                  >
                    {book.coverAt ? "Trocar imagem da capa" : "Colocar imagem na capa"}
                  </FileButton>
                  {book.coverAt > 0 && (
                    <button onClick={() => run(() => api.removeCover(book.id))}>
                      <ImageOff size={18} />
                      Tirar imagem da capa
                    </button>
                  )}
                  <button className="danger" onClick={() => setDeleting(book)}>
                    <Trash2 size={18} />
                    Excluir livro
                  </button>
                </Menu>
              </div>
            </li>
          );
        })}
      </ul>

      {trash.length > 0 && (
        <details className="trash">
          <summary>
            <Trash2 size={18} />
            Excluídos ({trash.length})
          </summary>
          <p>Ficam aqui por 30 dias e depois somem de vez.</p>
          <ul>
            {trash.map((book) => (
              <li key={book.id}>
                <span>
                  {book.title || UNTITLED}
                  <small>{book.letters ? readingTime(book.letters) : "Em branco"}</small>
                </span>
                <button className="pill" onClick={() => restore(book)}>
                  <Undo2 size={16} />
                  Recuperar
                </button>
                <button className="icon-button" aria-label={`Excluir ${book.title || UNTITLED} de vez`} title="Excluir de vez" onClick={() => setErasing(book)}>
                  <Trash2 size={18} />
                </button>
              </li>
            ))}
          </ul>
        </details>
      )}

      {error && <Notice alert text={error} onClose={() => setError("")} />}
      {deleted && !error && (
        <Notice
          text={`"${deleted.title || UNTITLED}" foi excluído.`}
          onUndo={() => restore(deleted)}
          onClose={() => setDeleted(null)}
        />
      )}
      {deleting && (
        <Dialog
          danger
          title="Excluir este livro?"
          text={`"${deleting.title || UNTITLED}" sai da estante com todas as páginas e músicas. Dá para recuperar em "Excluídos" por 30 dias.`}
          action="Excluir livro"
          onConfirm={() =>
            run(async () => {
              await api.deleteBook(deleting.id);
              setDeleted(deleting);
            })
          }
          onClose={() => setDeleting(null)}
        />
      )}
      {erasing && (
        <Dialog
          danger
          title="Excluir de vez?"
          text={`"${erasing.title || UNTITLED}" e as músicas dele serão apagados agora. Não dá para voltar atrás.`}
          action="Excluir de vez"
          onConfirm={() =>
            run(async () => {
              await api.eraseBook(erasing.id);
              setDeleted(null); // it can no longer be undone
            })
          }
          onClose={() => setErasing(null)}
        />
      )}
      {creating && (
        <Dialog
          title="Novo livro"
          input={{ label: "Título", value: "" }}
          action="Criar livro"
          onConfirm={(title) => run(async () => router.push(editUrl((await api.createBook(title)).id)))}
          onClose={() => setCreating(false)}
        />
      )}
      {renaming && (
        <Dialog
          title="Título do livro"
          input={{ label: "Título", value: renaming.title }}
          action="Salvar"
          onConfirm={(title) => run(() => api.renameBook(renaming.id, title))}
          onClose={() => setRenaming(null)}
        />
      )}
    </div>
  );
}
