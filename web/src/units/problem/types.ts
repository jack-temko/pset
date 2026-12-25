import type { Run } from '@/api/gen/doc';

export type { Run };

/** The three steps of help, each opened on purpose (P3). */
export type HelpKind = 'hint' | 'walkthrough' | 'answer';

export const HELP_KINDS: readonly HelpKind[] = [
  'hint',
  'walkthrough',
  'answer',
];

export const HELP_TITLE: Record<HelpKind, string> = {
  hint: 'Hint',
  walkthrough: 'Walkthrough',
  answer: 'Answer',
};

/** One step of help: written, or still being written and when it should be
 *  (P10). */
export type Help =
  | { status: 'ready'; runs: Run[] }
  | { status: 'writing'; seconds: number };

/** A figure under the statement. `src` is a drawing or an image; the sample
 *  data draws its own. */
export interface Figure {
  id: string;
  caption: string;
  /** Where the picture is. */
  src: string;
}

/** A part of the problem. A part the note skips shows dimmed and gets no
 *  help (P7). */
export interface Part {
  label: string;
  runs: Run[];
  skipped?: boolean;
}

/** Where the problem stands: found and ready, still being found, or not
 *  found after `tries` goes (P10, P16). */
export type Found =
  | { status: 'ready' }
  | { status: 'queued' }
  | { status: 'finding'; seconds?: number }
  /** Waiting on something only the student can give, such as the key. */
  | { status: 'waits'; what: string }
  | { status: 'failed'; tries: number; tried: string[] };

export interface ProblemData {
  id: string;
  /** "3.1 #7": the book's own label (P14). */
  label: string;
  /** A short generated title, 2 to 4 words: "RC step response". Empty when
   *  it has none. */
  title: string;
  /** The page it is on, for the page link; none for a problem written out,
   *  or not found yet. */
  page?: number;
  /** That page as the book numbers it, when it isn't "p." and the number. */
  pageText?: string;
  /** The professor's note, shown above the problem (P15). */
  note?: Run[];
  /** What it was typed as, for editing it: a reference PSet looks up, with
   *  the page the student said it is on, or the problem written out. */
  typed?: { text: string; find: boolean; page?: string };
  /** The note as it was typed, for editing it. */
  noteText?: string;
  statement: Run[];
  figures: Figure[];
  parts: Part[];
  /** The three steps of help; absent until PSet has started on them. */
  help?: Record<HelpKind, Help>;
  /** How PSet read its figures, one fact a line, and what it doubted. */
  reading?: { lines: Run[][]; doubts: Run[][] };
  found: Found;
  done: boolean;
  /** Opened, help read or time spent, but not done. */
  started?: boolean;
  /** Time spent on it, in minutes. */
  minutes?: number;
}

/** The items of a problem's menu: everything that is not the work itself
 *  (P4). */
export type ProblemMenuItem =
  | 'edit'
  | 'move-up'
  | 'move-down'
  | 'notes'
  | 'check-figure'
  | 'wrong-problem'
  | 'point-out'
  | 'remove';
