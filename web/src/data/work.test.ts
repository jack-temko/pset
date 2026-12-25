import { afterEach, describe, expect, it, vi } from 'vitest';

import type { Incident } from '@/api/gen/incident';
import type { Step } from '@/api/gen/step';
import type { Find, Question, Set } from '@/api/gen/work';

import { resetPlacesForTest } from './places';
import {
  boxAround,
  drawnBoxes,
  foundOf,
  problemMemory,
  typed,
  wireBoxes,
  workSet,
} from './work';

const step = (over: Partial<Step>): Step => ({
  id: 'st',
  seq: 1,
  subjectKind: 'question',
  subjectId: 'q1',
  name: 'find',
  state: 'done',
  attempts: 1,
  ...over,
});
const question = (over: Partial<Question>): Question => ({
  id: 'q1',
  seq: 1,
  setId: 's1',
  position: 1,
  text: '2.1 #1',
  label: '2.1 #1',
  notes: [],
  find: true,
  done: false,
  revealed: [],
  images: [],
  boxes: [],
  steps: [step({})],
  ...over,
});
const find: Find = {
  id: 'f1',
  seq: 7,
  questionId: 'q1',
  materialId: 'm1',
  versionId: 'v1',
  page: 95,
  boxes: [],
  figures: [{ label: '', w: 0.4, h: 0.2 }],
  statement: [{ t: 'Find ' }, { m: 'B' }],
};
const set: Set = {
  id: 's1',
  seq: 1,
  courseId: 'c1',
  title: 'Problem set 7',
  due: '',
  total: 2,
  done: 0,
  bar: [],
  steps: [],
  createdAt: '2026-12-01T00:00:00Z',
};
const key = {
  id: 'KEY',
  state: 'open',
  error: { what: 'No key.', why: 'PSet needs one.' },
} as Incident;

describe('where finding a problem stands', () => {
  const at = (over: Partial<Step>, f?: Find) =>
    foundOf(question({ steps: [step(over)] }), f, [key]);

  it('follows its find step', () => {
    expect(at({ state: 'waiting' })).toEqual({ status: 'queued' });
    expect(at({ state: 'running', typicalSeconds: 9 })).toEqual({
      status: 'finding',
      seconds: 9,
    });
    expect(at({ state: 'waiting', incidentId: 'KEY' })).toEqual({
      status: 'waits',
      what: 'No key.',
    });
    expect(at({ state: 'failed', attempts: 2, incidentId: 'KEY' })).toEqual({
      status: 'failed',
      tries: 2,
      tried: ['PSet needs one.'],
    });
    expect(at({}, find)).toEqual({ status: 'ready' });
  });

  it('waits, rather than searches, while the next try is a way off', () => {
    const in20 = new Date(Date.now() + 20 * 60_000).toISOString();
    expect(at({ state: 'retrying', retryAt: in20 })).toEqual({
      status: 'waits',
      what: 'PSet tries again by itself in about 20 min.',
    });
    const soon = new Date(Date.now() + 8000).toISOString();
    expect(at({ state: 'retrying', retryAt: soon }).status).toBe('finding');
  });

  it('is still finding between the step ending and its find arriving', () => {
    expect(at({})).toEqual({ status: 'finding' });
  });

  it('is there from the start for a problem written out', () => {
    // The step may be there and end at once: nothing was looked up.
    for (const steps of [[], [step({})]]) {
      expect(foundOf(question({ find: false, steps }), undefined, [])).toEqual({
        status: 'ready',
      });
    }
  });
});

describe('a set as the pane draws it', () => {
  const made = workSet(
    set,
    [
      question({
        id: 'q2',
        position: 9,
        find: false,
        steps: [],
        text: 'Sketch it.',
        label: 'Sketch it.',
      }),
      question({ notes: [[{ t: 'Do c only' }], [{ t: 'Give ' }, { m: 'B' }]] }),
    ],
    [find],
    [],
    [],
    (_, pdf) => `p. ${String(pdf - 12)}`,
  );

  it('is in the student’s order, each with what was found for it', () => {
    expect(made.problems.map((p) => p.id)).toEqual(['q1', 'q2']);
    expect(made.problems[0]).toMatchObject({
      page: 95,
      pageText: 'p. 83',
      statement: find.statement,
      noteText: 'Do c only\nGive \\(B\\)',
      typed: { text: '2.1 #1', find: true, page: undefined },
      figures: [{ caption: 'Figure 1', src: '/api/finds/f1/figures/0?seq=7' }],
    });
  });

  it('names one written out by its place, over its own text', () => {
    expect(made.problems[1]).toMatchObject({
      label: 'Problem 2',
      statement: [{ t: 'Sketch it.' }],
    });
    expect(made.problems[1].page).toBeUndefined();
  });

  it('has no page while it is looked up again: the find is of what it was', () => {
    const [again] = workSet(
      set,
      [question({ steps: [step({ state: 'waiting' })] })],
      [find],
      [],
      [],
      () => 'p. 83',
    ).problems;
    expect(again.found.status).toBe('queued');
    expect(again.page).toBeUndefined();
  });

  it('puts math back as it was typed', () => {
    expect(typed([{ t: 'a ' }, { m: 'x^2' }])).toBe('a \\(x^2\\)');
  });
});

describe('the box a page link outlines', () => {
  it('goes round everything on that page, and nothing on another', () => {
    const box = (page: number, x: number, y: number) =>
      ({ page, x, y, w: 0.25, h: 0.25, kind: 'text' }) as const;
    expect(
      boxAround([box(7, 0.25, 0.5), box(7, 0.5, 0.25), box(8, 0, 0)], 7),
    ).toEqual({ x: 0.25, y: 0.25, w: 0.5, h: 0.5 });
    expect(boxAround([box(8, 0, 0)], 7)).toBeUndefined();
  });
});

describe('boxes the student drew', () => {
  const drawn = [
    { pdf: 7, x: 0.1, y: 0.2, w: 0.5, h: 0.1 },
    { pdf: 7, x: 0.1, y: 0.4, w: 0.3, h: 0.2, kind: 'figure' as const },
  ];
  it('go as words unless they are a figure, and come back to draw on', () => {
    const boxes = wireBoxes(drawn);
    expect(boxes.map((b) => b.kind)).toEqual(['text', 'figure']);
    const q = question({ boxedVersionId: 'v1', boxes });
    expect(drawnBoxes(q, 'v1')).toHaveLength(2);
    expect(drawnBoxes(q, 'v2')).toEqual([]);
  });
  it('name a problem by its place until it is read', () => {
    const q = question({ text: '', label: '', boxedVersionId: 'v1' });
    const label = (f?: Find) =>
      workSet(set, [q], f ? [f] : [], [], [], String).problems[0].label;
    expect(label()).toBe('Problem 1');
    expect(label({ ...find, label: '2.14' })).toBe('2.14');
  });
});

describe('where the student is in a set', () => {
  afterEach(() => {
    resetPlacesForTest();
    vi.useRealTimers();
  });
  it('is there on the next visit, but the summary only while the page is', () => {
    vi.useFakeTimers();
    const here = problemMemory();
    here.set('s1', 'q2');
    here.set('s1#summary', '1');
    expect(problemMemory().get('s1')).toBe('q2');
    expect(problemMemory().get('s1#summary')).toBeUndefined();
    expect(here.get('s1#summary')).toBe('1');
  });
});
