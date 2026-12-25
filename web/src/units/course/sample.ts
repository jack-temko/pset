import { sampleStudy } from '@/design/study-sample';
import { TODAY } from '@/units/assignment-row/sample';
import type { StudyDay } from '@/units/heatmap';
import type { Memory } from '@/units/memory';
import { parseDueDate } from '@/units/set-line/dates';

export { TODAY };

export interface CourseSet {
  id: string;
  name: string;
  /** A local calendar date; none when the sheet gives none. */
  due?: Date;
  done: number;
  total: number;
  /** Shown only when PSet knows it. */
  minutesLeft?: number;
  /** Turned in, or every problem done. */
  finished?: boolean;
  /** What a finished one says at its right: "Turned in Dec 3". */
  finishedText?: string;
  /** Where it opens. */
  href?: string;
}

/** Why something could not be read in, in the student's words; with an
 *  incident, Try again can run it again. */
export interface ReadFailure {
  what: string;
  incident?: string;
}

/** One line of an assignment sheet, as the student reviews it. */
export interface ReadLine {
  id: string;
  /** The line as the sheet has it. */
  text: string;
  /** How many problems it becomes. */
  problems: number;
  /** Starts left out: not a problem to hand in, or already there. */
  skip?: boolean;
  /** What to know about it: "You already have it". */
  note?: string;
}

/** An assignment sheet being read in, failed, or waiting for review. */
export interface CourseRead {
  id: string;
  /** The file it came from. */
  source: string;
  /** "Reading, about 20 s", while it is being read. */
  reading?: string;
  /** It waits on what the page says over the lists. */
  waits?: boolean;
  failed?: ReadFailure;
  /** What was read, one group for each due date. */
  groups?: readonly {
    id: string;
    title: string;
    due?: Date;
    /** Adds to an assignment that is already there. */
    updates?: boolean;
    lines: readonly ReadLine[];
  }[];
}

export interface CourseMaterial {
  id: string;
  name: string;
  /** Listed under Textbooks, where problems are looked up first. */
  textbook?: boolean;
  pages: number;
  /** "Reading, about 2 min", while PSet reads it in. */
  reading?: string;
  /** It waits on what the page says over the lists. */
  waits?: boolean;
  failed?: ReadFailure;
  href?: string;
}

export interface CourseData {
  name: string;
  sets: readonly CourseSet[];
  materials: readonly CourseMaterial[];
  /** Assignment sheets not added yet. */
  reads?: readonly CourseRead[];
  /** What readings wait on that only the student can give (the key), each
   *  said once over the lists. */
  waiting?: readonly { what: string; fix?: string }[];
  /** Study by day for this course alone, oldest first: the heatmap and the
   *  week's figures come from it. */
  study: readonly StudyDay[];
  /** Dollars spent on the course so far. */
  cost: number;
  /** Dollars spent on the course this month. */
  monthCost: number;
  /** The last 14 days' spend, oldest first, for the sparkline. */
  costSpark: readonly number[];
  /** What PSet remembers about the course, newest first. */
  memories: readonly Memory[];
}

/** One course's slice of the sample year, kept for it alone. */
const STUDY: StudyDay[] = sampleStudy().map((d) => ({
  ...d,
  courses: d.courses.map((c) => ({ ...c, course: 'ECE 210' })),
}));
const COST = 4.2;
const dayMinutes = (d: StudyDay) =>
  d.courses.reduce((n, c) => n + c.minutes, 0);
const TOTAL_MINUTES = STUDY.reduce((n, d) => n + dayMinutes(d), 0);

const day = (d: number) =>
  parseDueDate(`2026-10-${String(d).padStart(2, '0')}`);

const finished = (n: number): CourseSet => ({
  id: `done-${String(n)}`,
  name: `Problem set ${String(n)}`,
  due: day(n * 2),
  done: 5,
  total: 5,
  finished: true,
  finishedText: `Turned in Oct ${String(n * 2)}`,
});

export const MEMORIES = [
  'Prefers worked examples before the answer',
  'Uses SI units in every answer',
  'Skips the review of vector calculus',
  'Studies in the evening, in short sessions',
  'Wants the reason for each step, not only the steps',
  'Is weakest on Gauss’s law with a changing field',
  'Writes answers with the units spelled out',
  'Checks the guide only after a first try',
];

const remembered = (texts: readonly string[]): Memory[] =>
  texts.map((text, i) => ({
    id: `m${String(i)}`,
    text,
    source: 'you',
    at: '2026-10-01',
  }));

/** The usual course: one set to do, three materials, six finished sets. */
export const ECE: CourseData = {
  name: 'ECE 210',
  sets: [
    {
      id: 'ps7',
      name: 'Problem set 7',
      due: day(15),
      done: 2,
      total: 6,
      minutesLeft: 70,
    },
    ...[1, 2, 3, 4, 5, 6].map(finished),
  ],
  materials: [
    { id: 'griffiths', name: 'Griffiths', textbook: true, pages: 640 },
    {
      id: 'slides',
      name: 'Lecture slides, weeks 1 to 6',
      pages: 212,
    },
    {
      id: 'sheet7',
      name: 'Problem set 7',
      pages: 3,
    },
  ],
  study: STUDY,
  cost: COST,
  monthCost: 1.1,
  costSpark: STUDY.slice(-14).map(
    (d) => (dayMinutes(d) / TOTAL_MINUTES) * COST,
  ),
  memories: remembered(MEMORIES),
};

/** Every set is finished or none has a date. */
export const NOTHING_DUE: CourseData = {
  ...ECE,
  sets: ECE.sets.filter((s) => s.done === s.total),
};

export const EMPTY: CourseData = {
  ...ECE,
  sets: [],
  materials: [],
  study: [],
  cost: 0,
  monthCost: 0,
  costSpark: Array.from({ length: 14 }, () => 0),
  memories: [],
};

export const READING_IN: CourseData = {
  ...ECE,
  materials: [
    ...ECE.materials,
    {
      id: 'exam',
      name: 'Midterm 2024',
      pages: 0,
      reading: 'Reading, about 2 min',
    },
  ],
};

/** A sheet read and waiting for the student, over one still being read. */
export const REVIEW: CourseData = {
  ...ECE,
  reads: [
    {
      id: 'r1',
      source: 'Problem set 8.pdf',
      groups: [
        {
          id: 'g1',
          title: 'Problem set 8',
          due: day(22),
          lines: [
            { id: 'l1', text: '4.2: 1, 4, 6 (do c, 6 pts each)', problems: 3 },
            {
              id: 'l2',
              text: 'Sketch the field lines of a gapped core and label the fringing.',
              problems: 1,
            },
            {
              id: 'l3',
              text: 'Read sections 4.3 and 4.4 before Thursday.',
              problems: 0,
              skip: true,
              note: 'Not a problem to hand in',
            },
          ],
        },
      ],
    },
    { id: 'r2', source: 'Homework 9.pdf', reading: 'Reading, about 20 s' },
  ],
};

/** What went wrong while reading in: one failed, the rest wait on the key. */
export const TROUBLE: CourseData = {
  ...ECE,
  waiting: [
    {
      what: 'There’s no OpenRouter key yet.',
      fix: 'Add your OpenRouter key in Settings, under Model.',
    },
  ],
  reads: [{ id: 'r2', source: 'Homework 9.pdf', waits: true }],
  materials: [
    ...ECE.materials,
    {
      id: 'broken',
      name: 'Past exam 2024',
      pages: 0,
      failed: { what: 'PSet couldn’t open this PDF.', incident: 'ABC123' },
    },
  ],
};

const LONG =
  'Electromagnetics and the physics of electrical machines, lecture notes, week 6: magnetic circuits';

export const STRESS: CourseData = {
  ...ECE,
  name: 'Electromagnetics and the physics of electrical machines',
  sets: Array.from({ length: 12 }, (_, i) => ({
    id: `s${String(i)}`,
    name: `Problem set ${String(i + 1)}: ${LONG}`,
    due: i < 8 ? day(14 + i * 2) : undefined,
    done: i < 8 ? i % 5 : 6,
    total: i < 8 ? 99 : 6,
    finished: i >= 8,
    minutesLeft: i < 8 ? 600 + i : undefined,
  })),
  materials: Array.from({ length: 9 }, (_, i) => ({
    id: `m${String(i)}`,
    name: `${LONG} (${String(i + 1)})`,
    pages: 1200 + i,
    reading: i === 8 ? 'Reading, about 45 min' : undefined,
  })),
  study: STUDY.map((d) => ({
    ...d,
    questions: (d.questions ?? 0) * 80,
    courses: d.courses.map((c) => ({
      course: 'Electromagnetics and the physics of electrical machines',
      minutes: c.minutes * 40,
    })),
  })),
  cost: 1234.5,
  monthCost: 321.5,
  memories: remembered(MEMORIES.map((m) => `${m}: ${LONG}`)),
};
