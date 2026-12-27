// Generated cover art: flat shapes over the song's colour, one composition per song.
const SHAPES = [
  <><circle cx="20" cy="17" r="8" fill="#fff" opacity=".9" /><path d="M0 40V29q10-8 20 0t20 0v11z" fill="#000" opacity=".28" /></>,
  <><path d="M20 4 36 40H4z" fill="#000" opacity=".28" /><circle cx="29" cy="13" r="5" fill="#fff" opacity=".9" /></>,
  <><path d="M0 0h20a20 20 0 0 1-20 20z" fill="#fff" opacity=".9" /><path d="M40 40H20a20 20 0 0 1 20-20z" fill="#000" opacity=".28" /></>,
  <><path d="M6 40V20a14 14 0 0 1 28 0v20z" fill="#000" opacity=".28" /><path d="M14 40V22a6 6 0 0 1 12 0v18z" fill="#fff" opacity=".9" /></>,
  <><circle cx="20" cy="20" r="15" fill="#000" opacity=".28" /><path d="M20 5a15 15 0 0 1 0 30z" fill="#fff" opacity=".9" /></>,
];

export default function Cover({ color, art, size }: { color: string | undefined; art: number; size: number }) {
  return (
    <svg className="cover" viewBox="0 0 40 40" width={size} height={size} aria-hidden="true">
      <path d="M0 0h40v40H0z" fill={color ?? "#c9cbd1"} />
      {color && SHAPES[art % SHAPES.length]}
    </svg>
  );
}

const BOOK_COLORS = ["#24527a", "#7a2e3a", "#2d5b48", "#5a3f7d", "#8a5418", "#2f4858"];

// The cover of a book: the picture chosen for it, or one drawn with its title. Give its width in CSS.
export function BookCover({ id, title, coverAt }: { id: number; title: string; coverAt: number }) {
  if (coverAt)
    return (
      <span className="book-cover">
        {/* A file of the book, already in the right size. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={`/api/books/${id}/cover?v=${coverAt}`} alt={title} />
      </span>
    );
  return (
    <span className="book-cover" style={{ background: BOOK_COLORS[id % BOOK_COLORS.length] }}>
      <span className="book-cover-title" data-long={title.length > 32 || undefined}>
        {title}
      </span>
      <svg viewBox="0 0 40 40" aria-hidden="true">
        {SHAPES[(id * 2) % SHAPES.length]}
      </svg>
    </span>
  );
}
