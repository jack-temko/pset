import { assets } from '@/api/client';
import type { Run } from '@/api/gen/doc';
import type { Incident } from '@/api/gen/incident';
import type { Box, Find, Question, Reading, Set } from '@/api/gen/work';
import type { Box as Drawn, Rect } from '@/units/material/types';
import type { Found, ProblemData } from '@/units/problem/types';
import type { WorkSet } from '@/units/work/sets';
import { pageMemory, type Memory } from '@/units/work/memory';

import { dueOf, minutesLeftOf } from './home';
import { currentPlace, keepPlace } from './places';

/** The work pane against the server: a set's questions, finds and readings
 *  as the problems it draws. */

/** Where finding a problem stands, from its find step. A problem written out
 *  has none and is there already. */
export function foundOf(
  q: Question,
  find: Find | undefined,
  incidents: readonly Incident[],
  now = new Date(),
): Found {
  const step = q.steps.find((s) => s.name === 'find');
  // One written out is there whatever its step says: nothing is looked up.
  if (step === undefined || !q.find) return { status: 'ready' };
  const why = incidents.find((i) => i.id === step.incidentId);
  switch (step.state) {
    case 'failed':
      return {
        status: 'failed',
        tries: step.attempts,
        tried: why?.error.why === undefined ? [] : [why.error.why],
      };
    case 'waiting':
    case 'not_asked':
      return step.incidentId === undefined
        ? { status: 'queued' }
        : {
            status: 'waits',
            what: why?.error.what ?? 'Something it needs isn’t there yet.',
          };
    case 'retrying': {
      // After an outage the next try can be half an hour off: that is a
      // wait, not a search going on.
      const wait = Date.parse(step.retryAt ?? '') - now.getTime();
      if (wait > 60_000) {
        return {
          status: 'waits',
          what: `PSet tries again by itself in about ${String(Math.round(wait / 60_000))} min.`,
        };
      }
      return { status: 'finding', seconds: step.typicalSeconds };
    }
    case 'running':
      return { status: 'finding', seconds: step.typicalSeconds };
    default:
      // Done, and its find is on its way to this page.
      return find === undefined ? { status: 'finding' } : { status: 'ready' };
  }
}

/** Runs as they are typed: math goes back between its marks. */
export const typed = (runs: readonly Run[]): string =>
  runs.map((r) => (r.m === undefined ? (r.t ?? '') : `\\(${r.m}\\)`)).join('');

/** Lines of runs as one, each on its own line. */
const lines = (all: readonly Run[][]): Run[] =>
  all.flatMap((l, i) => (i === 0 ? l : [{ t: '\n' }, ...l]));

export function problemOf(
  q: Question,
  find: Find | undefined,
  reading: Reading | undefined,
  incidents: readonly Incident[],
  /** A page of a material as its book numbers it. */
  pageText: (materialId: string, pdf: number) => string,
  /** The page the student said, as the first textbook numbers it. */
  pinText: (pdf: number) => string,
): ProblemData {
  const found = foundOf(q, find, incidents);
  // While it is looked up again, the find is of what it was before.
  const at =
    found.status === 'ready' &&
    find?.materialId !== undefined &&
    find.page !== undefined
      ? {
          page: find.page,
          pageText: pageText(find.materialId, find.page),
        }
      : {};
  return {
    id: q.id,
    // One added by boxing is named by what is read in its boxes.
    label: q.label === '' ? (find?.label ?? '') : q.label,
    // Nothing on the server names a problem in words.
    title: '',
    ...at,
    note: q.notes.length > 0 ? lines(q.notes) : undefined,
    typed: {
      text: q.text,
      find: q.find,
      page:
        q.pinPage === undefined || q.pinPage === 0
          ? undefined
          : pinText(q.pinPage),
    },
    noteText: q.notes.map(typed).join('\n'),
    statement:
      find !== undefined && find.statement.length > 0
        ? find.statement
        : [{ t: q.text }],
    figures: (find?.figures ?? []).map((f, i) => ({
      id: `${find?.id ?? ''}-${String(i)}`,
      caption: f.label === '' ? `Figure ${String(i + 1)}` : f.label,
      // A find found again keeps its id and draws other figures: its seq
      // makes the picture ask again.
      src: assets.url(
        `/api/finds/${find?.id ?? ''}/figures/${String(i)}?seq=${String(find?.seq ?? 0)}`,
      ),
    })),
    parts: [],
    reading: reading && { lines: reading.lines, doubts: reading.doubts },
    found,
    done: q.done,
    started: (q.seconds ?? 0) > 0 || q.revealed.length > 0,
    minutes: Math.round((q.seconds ?? 0) / 60),
  };
}

export function workSet(
  s: Set,
  questions: readonly Question[],
  finds: readonly Find[],
  readings: readonly Reading[],
  incidents: readonly Incident[],
  pageText: (materialId: string, pdf: number) => string,
  pinText: (pdf: number) => string = String,
): WorkSet {
  return {
    id: s.id,
    name: s.title,
    due: dueOf(s),
    minutesLeft: minutesLeftOf(s),
    turnedInAt: s.turnedInAt === undefined ? undefined : new Date(s.turnedInAt),
    finishedAt: s.finishedAt === undefined ? undefined : new Date(s.finishedAt),
    problems: [...questions]
      .sort((a, b) => a.position - b.position)
      .map((q, i) => {
        const p = problemOf(
          q,
          finds.find((f) => f.questionId === q.id),
          readings.find((r) => r.questionId === q.id),
          incidents,
          pageText,
          pinText,
        );
        // The server names one written out by its own first words, which are
        // right under the name: its place says it better.
        return q.find && p.label !== ''
          ? p
          : { ...p, label: `Problem ${String(i + 1)}` };
      }),
  };
}

/** The one box round a problem's boxes on its page, for the page link's
 *  outline: its words and its figures together. */
export function boxAround(
  boxes: readonly Box[],
  page: number,
): Rect | undefined {
  const on = boxes.filter((b) => b.page === page);
  if (on.length === 0) return undefined;
  const x = Math.min(...on.map((b) => b.x));
  const y = Math.min(...on.map((b) => b.y));
  return {
    x,
    y,
    w: Math.max(...on.map((b) => b.x + b.w)) - x,
    h: Math.max(...on.map((b) => b.y + b.h)) - y,
  };
}

/** The boxes the student drew, as the server takes them. */
export const wireBoxes = (boxes: readonly Drawn[]): Box[] =>
  boxes.map(({ pdf, x, y, w, h, kind }) => ({
    page: pdf,
    x,
    y,
    w,
    h,
    kind: kind ?? 'text',
  }));

/** The boxes a problem has from before, to draw on from. Those on another
 *  version of the book are of other pages. */
export const drawnBoxes = (q: Question, versionId: string): Drawn[] =>
  q.boxedVersionId === versionId
    ? q.boxes.map(({ page, x, y, w, h, kind }) => ({
        pdf: page,
        x,
        y,
        w,
        h,
        kind,
      }))
    : [];

/** Where the student is in a set: the problem is kept on the server for the
 *  next visit, the summary only while the page is open. The set's places
 *  must have been read by the time the pane asks. */
export function problemMemory(here = pageMemory()): Memory {
  return {
    get: (key) =>
      here.get(key) ??
      (key.includes('#')
        ? undefined
        : currentPlace({ ownerKind: 'set', ownerId: key, kind: 'problem' })
            ?.questionId),
    set: (key, value) => {
      if (here.get(key) === value) return;
      here.set(key, value);
      if (key.includes('#')) return;
      keepPlace({
        ownerKind: 'set',
        ownerId: key,
        kind: 'problem',
        questionId: value,
      });
    },
  };
}
