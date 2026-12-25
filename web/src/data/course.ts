import type { Done, Took } from '@/api/gen/action';
import type { Course } from '@/api/gen/course';
import type { Incident } from '@/api/gen/incident';
import type { Material } from '@/api/gen/material';
import type { Memory } from '@/api/gen/remember';
import type { Totals } from '@/api/gen/spend';
import type { Step } from '@/api/gen/step';
import type {
  Assignment,
  AssignmentRow,
  ImportGroup,
  Read,
  Set as WorkSet,
} from '@/api/gen/work';
import { plural } from '@/lib/format';
import { materialHref, setHref } from '@/screens/hrefs';
import type {
  CourseData,
  CourseMaterial,
  CourseRead,
  CourseSet,
  ReadFailure,
  ReadLine,
} from '@/units/course/sample';
import { parseDueDate } from '@/units/set-line/dates';

import { SPARK_DAYS } from './days';
import { dueOf, isFinished, minutesLeftOf } from './home';
import { memoryRow } from './memories';

/** The course page against the store: what each thing on it says. */

const DAY = new Intl.DateTimeFormat('en-US', {
  month: 'short',
  day: 'numeric',
});

/** "about 20 s", "about 2 min": how long is left, never to the second. */
export function about(seconds: number): string {
  if (seconds < 55) {
    return `about ${String(Math.max(5, Math.round(seconds / 5) * 5))} s`;
  }
  return `about ${String(Math.max(1, Math.round(seconds / 60)))} min`;
}

export const setRow = (s: WorkSet): CourseSet => ({
  id: s.id,
  name: s.title,
  due: dueOf(s),
  done: s.done,
  total: s.total,
  minutesLeft: minutesLeftOf(s),
  finished: isFinished(s),
  finishedText:
    s.turnedInAt !== undefined
      ? `Turned in ${DAY.format(new Date(s.turnedInAt))}`
      : s.finishedAt !== undefined
        ? `Finished ${DAY.format(new Date(s.finishedAt))}`
        : undefined,
  href: setHref(s.courseId, s.id),
});

/** The first step that failed for good, in the words of its incident. */
function failureOf(
  steps: readonly Step[],
  incidents: readonly Incident[],
): ReadFailure | undefined {
  const step = steps.find((s) => s.state === 'failed');
  if (step === undefined) return undefined;
  const incident = incidents.find((i) => i.id === step.incidentId);
  return {
    what: incident?.error.what ?? 'PSet couldn’t read this.',
    incident: incident?.state === 'open' ? incident.id : undefined,
  };
}

/** How reading a material in is going, until its pages are read. What comes
 *  after (its contents, its numbering, search) goes on unsaid: the student
 *  can read it already. */
function readingOf(m: Material): string | undefined {
  const { progress } = m;
  if (progress === undefined) {
    // Not looked at yet: nobody knows how long it is.
    return m.pageCount === 0 && m.steps.some((s) => s.state !== 'done')
      ? 'Reading'
      : undefined;
  }
  if (progress.secondsLeft !== undefined) {
    return `Reading, ${about(progress.secondsLeft)}`;
  }
  return progress.done > 0
    ? `Reading, ${String(progress.done)} of ${plural(progress.total, 'page', 'pages')}`
    : 'Reading';
}

export function materialRow(
  m: Material,
  incidents: readonly Incident[],
): CourseMaterial {
  const failed = failureOf(m.steps, incidents);
  const reading = failed === undefined ? readingOf(m) : undefined;
  return {
    id: m.id,
    name: m.title,
    textbook: m.textbook,
    pages: m.pageCount,
    reading,
    // Only while its pages are still to read: what waits after that keeps
    // nobody from opening it.
    waits: reading !== undefined && stuck(m.steps).length > 0,
    failed,
    href: materialHref(m.courseId, m.id),
  };
}

const NOTES: Partial<Record<AssignmentRow['kind'], string>> = {
  other: 'Not a problem to hand in',
};

/** A line of a sheet, as the student ticks it. One already in the assignment
 *  it updates, or that is no problem, starts left out. */
function lineOf(row: AssignmentRow, id: string): ReadLine {
  const added = row.added === true;
  const problems =
    row.kind === 'other'
      ? 0
      : row.kind === 'textbook' && row.labels.length > 0
        ? row.labels.length - (added ? 0 : row.present.length)
        : 1;
  return {
    id,
    text: row.text,
    problems,
    skip: row.kind === 'other' || added,
    note: added
      ? 'You already have it'
      : row.unread === true
        ? 'PSet couldn’t tell which problems these are, so it adds the line as written'
        : NOTES[row.kind],
  };
}

const lineId = (group: number, row: number) =>
  `${String(group)}.${String(row)}`;

export function readRow(r: Read, incidents: readonly Incident[]): CourseRead {
  const step = r.steps.at(-1);
  const base = { id: r.id, source: r.source };
  if (r.assignment !== undefined) {
    return {
      ...base,
      groups: r.assignment.groups.map((g, i) => ({
        id: String(i),
        title: g.title,
        due: g.due === '' ? undefined : parseDueDate(g.due),
        updates: g.setId !== undefined && g.setId !== '',
        lines: g.rows.map((row, j) => lineOf(row, lineId(i, j))),
      })),
    };
  }
  const failed = failureOf(r.steps, incidents);
  if (failed !== undefined) return { ...base, failed };
  if (stuck(r.steps).length > 0) return { ...base, waits: true };
  const typical = step?.typicalSeconds;
  return {
    ...base,
    reading: typical === undefined ? 'Reading' : `Reading, ${about(typical)}`,
  };
}

/** The groups to add: each date's kept lines, whole, since a line carries the
 *  professor's notes. A line that is no problem is kept only if ticked, and
 *  then as written. A line PSet couldn't read as a reference goes as written
 *  too, not looked up. */
export function importGroups(
  a: Assignment,
  kept: readonly ReadLine[],
): ImportGroup[] {
  const ids = new Set(kept.map((l) => l.id));
  return a.groups.flatMap((g, i) => {
    const rows = g.rows.flatMap((row, j) =>
      ids.has(lineId(i, j))
        ? [
            {
              text: row.text,
              find: row.kind === 'textbook' && row.unread !== true,
            },
          ]
        : [],
    );
    if (rows.length === 0) return [];
    const setId = g.setId === '' ? undefined : g.setId;
    return [{ title: g.title, due: g.due, rows, ...(setId ? { setId } : {}) }];
  });
}

/** A step that waits on something only the student can give. One waiting its
 *  turn names no incident. */
const stuck = (steps: readonly Step[]) =>
  steps.filter((s) => s.state === 'waiting' && s.incidentId !== undefined);

/** What these steps wait on, each said once: one open incident is shared by
 *  every step waiting on the same thing. */
export function waitingOn(
  steps: readonly Step[],
  incidents: readonly Incident[],
): NonNullable<CourseData['waiting']> {
  const named = new Set(stuck(steps).map((s) => s.incidentId));
  return incidents
    .filter((i) => i.state === 'open' && named.has(i.id))
    .map((i) => ({ what: i.error.what, fix: i.error.fix }));
}

/** Everything the page shows. Study and spend by day are read apart,
 *  and draw empty when they can't be. */
export function courseData(
  course: Course,
  sets: readonly WorkSet[],
  materials: readonly Material[],
  reads: readonly Read[],
  incidents: readonly Incident[],
  spend: { month: Totals; allTime: Totals } | undefined,
  memories: readonly Memory[] = [],
  days: Pick<CourseData, 'study' | 'costSpark'> = {
    study: [],
    costSpark: Array.from({ length: SPARK_DAYS }, () => 0),
  },
): CourseData {
  const costOf = (t: Totals | undefined) =>
    t?.byCourse.find((c) => c.courseId === course.id)?.total.cost ?? 0;
  return {
    name: course.name,
    sets: sets.map(setRow),
    materials: materials.map((m) => materialRow(m, incidents)),
    reads: reads.map((r) => readRow(r, incidents)),
    waiting: waitingOn(
      [...materials, ...reads].flatMap((x) => x.steps),
      incidents,
    ),
    ...days,
    cost: costOf(spend?.allTime),
    monthCost: costOf(spend?.month),
    memories: memories.map(memoryRow),
  };
}

const TOOK: Partial<Record<Took['kind'], [string, string]>> = {
  set: ['assignment', 'assignments'],
  material: ['material', 'materials'],
  question: ['problem', 'problems'],
};

const list = new Intl.ListFormat('en-US');

/** "Removed Problem set 4 and its 12 problems." What went that the student
 *  never named (finds, steps) is left out. */
export function removedText(name: string, done: Done): string {
  const parts = (done.took ?? []).flatMap((t) => {
    const words = TOOK[t.kind];
    return words && t.n > 0 ? [plural(t.n, ...words)] : [];
  });
  return parts.length === 0
    ? `Removed ${name}.`
    : `Removed ${name} and its ${list.format(parts)}.`;
}
