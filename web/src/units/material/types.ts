import type { Run } from '@/api/gen/pagenum';
import { PageMap } from '@/lib/pages';

/** One line of a book's contents: its title, the printed page it starts on
 *  and what is under it. Two levels are shown; deeper ones fold. */
export interface Section {
  title: string;
  /** The PDF page it starts on. */
  page: number;
  sections?: readonly Section[];
}

/** A book as the pane reads it. Every page travels as its PDF page; only what
 *  is shown and typed is the number printed on it, and `runs` turn one into
 *  the other. A cover or a plate has no printed number. */
export interface Book {
  /** The number of PDF pages. */
  pdfPages: number;
  /** Where the printed numbers run: PDF page = printed page + offset, from
   *  each run's page on. None: the pages are numbered as the PDF has them. */
  runs: readonly Run[];
  /** Width over height of a page. */
  aspect: number;
  contents: readonly Section[];
}

/** A rectangle on a page, each side as a share (0 to 1) of the page. */
export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** A box drawn on a page, which the pane hands back on Done. */
export interface Box extends Rect {
  /** The PDF page it is on. */
  pdf: number;
  /** What it is round: a figure, or (left out) the problem's words. */
  kind?: 'text' | 'figure';
}

const maps = new WeakMap<readonly Run[], PageMap>();
/** A book's page map, made once. */
function mapOf(book: Book): PageMap {
  let m = maps.get(book.runs);
  if (m === undefined) {
    m = new PageMap([...book.runs]);
    maps.set(book.runs, m);
  }
  return m;
}

/** The printed number of a PDF page, or undefined when it has none. */
export const printedOf = (book: Book, pdf: number): number | undefined =>
  pdf < 1 || pdf > book.pdfPages
    ? undefined
    : (mapOf(book).printed(pdf) ?? undefined);

/** The last printed page. */
export const lastPrinted = (book: Book): number =>
  printedOf(book, book.pdfPages) ?? book.pdfPages;

/** The PDF page of a printed page, or the one beside where a lost page would
 *  be; always a page the book has. */
export const pdfOf = (book: Book, printed: number): number =>
  Math.max(1, Math.min(book.pdfPages, mapOf(book).nearest(printed)));

/** A PDF page as the student reads it: "p. 112", or "PDF 3" with no number. */
export function pageLabel(book: Book, pdf: number): string {
  const printed = printedOf(book, pdf);
  return printed === undefined ? `PDF ${String(pdf)}` : `p. ${String(printed)}`;
}
