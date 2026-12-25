import { describe, expect, it } from 'vitest';

import type { Incident } from '@/api/gen/incident';
import type { Material } from '@/api/gen/material';
import type { Step } from '@/api/gen/step';
import type { Assignment, AssignmentRow, Read } from '@/api/gen/work';

import {
  about,
  importGroups,
  materialRow,
  readRow,
  removedText,
  waitingOn,
} from './course';

const step = (over: Partial<Step>): Step => ({
  id: 'st1',
  seq: 1,
  subjectKind: 'version',
  subjectId: 'v1',
  name: 'read_pages',
  state: 'done',
  attempts: 1,
  ...over,
});
const material = (over: Partial<Material>): Material => ({
  id: 'm1',
  seq: 1,
  courseId: 'c1',
  title: 'Griffiths',
  versionId: 'v1',
  pageCount: 640,
  aspect: 1.3,
  pageRuns: [],
  textbook: true,
  steps: [step({})],
  addedAt: '2026-12-01T00:00:00Z',
  ...over,
});
const incident = (over: Partial<Incident>): Incident => ({
  id: 'KEY',
  seq: 1,
  error: {
    id: 'key.missing',
    what: 'No key.',
    fix: 'Add it.',
    scope: 'inline',
    chain: [],
  },
  kind: 'waiting_on_you',
  born: 'step',
  state: 'open',
  count: 1,
  firstAt: '2026-12-01T00:00:00Z',
  lastAt: '2026-12-01T00:00:00Z',
  ...over,
});
const line = (over: Partial<AssignmentRow>): AssignmentRow => ({
  kind: 'textbook',
  text: '2.1: 1, 4 (do c)',
  labels: ['2.1 #1', '2.1 #4'],
  notes: ['do c'],
  present: [],
  changed: [],
  ...over,
});

describe('a material’s row', () => {
  it('says its pages once they are read, whatever is still going on after', () => {
    const row = materialRow(
      material({
        steps: [
          step({}),
          step({ name: 'contents', state: 'waiting', incidentId: 'KEY' }),
        ],
      }),
      [],
    );
    expect(row).toMatchObject({ pages: 640, waits: false });
    expect(row.reading).toBeUndefined();
  });

  it('says how the reading goes, as well as PSet knows', () => {
    const reading = (progress: Material['progress']) =>
      materialRow(
        material({ progress, steps: [step({ state: 'running' })] }),
        [],
      ).reading;
    expect(reading({ done: 40, total: 640, secondsLeft: 130 })).toBe(
      'Reading, about 2 min',
    );
    expect(reading({ done: 40, total: 640 })).toBe('Reading, 40 of 640 pages');
    expect(reading({ done: 0, total: 640 })).toBe('Reading');
  });

  it('says what failed in the incident’s words, and offers it again only while open', () => {
    const m = material({
      steps: [step({ state: 'failed', incidentId: 'KEY' })],
    });
    expect(materialRow(m, [incident({})]).failed).toEqual({
      what: 'No key.',
      incident: 'KEY',
    });
    expect(
      materialRow(m, [incident({ state: 'dismissed' })]).failed?.incident,
    ).toBeUndefined();
    expect(materialRow(m, []).failed?.what).not.toBe('');
  });
});

describe('what readings wait on', () => {
  it('is said once for all of them, and not for one waiting its turn', () => {
    const waits = step({ state: 'waiting', incidentId: 'KEY' });
    expect(waitingOn([waits, waits], [incident({})])).toEqual([
      { what: 'No key.', fix: 'Add it.' },
    ]);
    expect(waitingOn([step({ state: 'waiting' })], [incident({})])).toEqual([]);
  });
});

describe('a sheet that was read', () => {
  const assignment: Assignment = {
    title: 'Problem Set 7',
    groups: [
      {
        due: '2026-12-29',
        title: 'Problem Set 7',
        gone: [],
        rows: [
          line({}),
          line({ kind: 'own', text: 'Sketch it.', labels: [] }),
          line({ kind: 'other', text: 'Read 2.2.', labels: [] }),
          line({ text: 'the odd ones', labels: [], unread: true }),
        ],
      },
      {
        due: '',
        title: 'Extra',
        gone: [],
        setId: 's9',
        rows: [line({ added: true })],
      },
    ],
  };
  const read = readRow(
    {
      id: 'r1',
      seq: 1,
      courseId: 'c1',
      source: 'ps7.pdf',
      sheetId: 'm1',
      steps: [step({ name: 'read' })],
      assignment,
      createdAt: '2026-12-01T00:00:00Z',
    } satisfies Read,
    [],
  );
  const lines = read.groups?.flatMap((g) => g.lines) ?? [];

  it('starts with what is no problem, or already there, left out', () => {
    expect(lines.map((l) => l.skip)).toEqual([false, false, true, false, true]);
    expect(lines.map((l) => l.problems)).toEqual([2, 1, 0, 1, 2]);
  });

  it('adds the kept lines whole, so the professor’s notes go with them', () => {
    expect(
      importGroups(
        assignment,
        lines.filter((l) => !l.skip),
      ),
    ).toEqual([
      {
        title: 'Problem Set 7',
        due: '2026-12-29',
        rows: [
          { text: '2.1: 1, 4 (do c)', find: true },
          { text: 'Sketch it.', find: false },
          { text: 'the odd ones', find: false },
        ],
      },
    ]);
  });

  it('updates the assignment it names', () => {
    expect(importGroups(assignment, lines.slice(-1))[0]?.setId).toBe('s9');
  });
});

describe('words', () => {
  it('round time the way people say it', () => {
    expect([3, 22, 54, 58, 130, 600].map(about)).toEqual([
      'about 5 s',
      'about 20 s',
      'about 55 s',
      'about 1 min',
      'about 2 min',
      'about 10 min',
    ]);
  });
  it('count what a removal took, without PSet’s own things', () => {
    const done = {
      seq: 1,
      took: [
        { kind: 'question' as const, n: 12 },
        { kind: 'find' as const, n: 9 },
      ],
    };
    expect(removedText('Problem set 4', done)).toBe(
      'Removed Problem set 4 and its 12 problems.',
    );
    expect(removedText('ECE 210', { seq: 1 })).toBe('Removed ECE 210.');
  });
});
