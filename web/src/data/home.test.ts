import { describe, expect, it } from 'vitest';

import type { Course } from '@/api/gen/course';
import type { Material } from '@/api/gen/material';
import type { Set } from '@/api/gen/work';

import { courseRows, homeSets, isFinished, minutesLeftOf } from './home';

const course = (id: string, name: string): Course => ({
  id,
  seq: 1,
  name,
  createdAt: '2026-11-01T00:00:00Z',
});
const set = (over: Partial<Set>): Set => ({
  id: 's1',
  seq: 1,
  courseId: 'c1',
  title: 'Problem set 4',
  due: '2026-12-28',
  total: 6,
  done: 2,
  bar: [],
  steps: [],
  createdAt: '2026-12-01T00:00:00Z',
  ...over,
});

describe('Home’s assignments', () => {
  const courses = [course('c1', 'ECE 210')];

  it('are named from the store’s course and open their own addresses', () => {
    expect(homeSets([set({})], courses)[0]).toMatchObject({
      set: 'Problem set 4',
      course: 'ECE 210',
      href: '/courses/c1/work?set=s1',
      courseHref: '/courses/c1',
      due: new Date(2026, 11, 28),
    });
  });

  it('leave out the finished, the turned in, and one whose course is not in yet', () => {
    expect(
      homeSets(
        [
          set({ done: 6 }),
          set({ turnedInAt: '2026-12-02T00:00:00Z' }),
          set({ courseId: 'c2' }),
        ],
        courses,
      ),
    ).toEqual([]);
  });

  it('keep one with no problems yet and no date', () => {
    const s = set({ total: 0, done: 0, due: '' });
    expect(isFinished(s)).toBe(false);
    expect(homeSets([s], courses)[0]?.due).toBeUndefined();
  });

  it('say the time left only while there is some', () => {
    const estimate = { seconds: 4210, low: 1, high: 2 };
    expect(minutesLeftOf(set({ estimate }))).toBe(70);
    expect(minutesLeftOf(set({ estimate, done: 6 }))).toBeUndefined();
    expect(minutesLeftOf(set({}))).toBeUndefined();
  });
});

describe('Home’s courses', () => {
  it('count what is to do, the materials and the week, each their own', () => {
    const rows = courseRows(
      [course('c1', 'ECE 210'), course('c2', 'Statics')],
      [set({}), set({ id: 's2', done: 6 })],
      [{ id: 'm1', courseId: 'c1' } as Material],
      {
        homework: 0,
        reading: 0,
        asking: 0,
        total: 30,
        byCourse: [{ courseId: 'c2', minutes: 30 }],
      },
    );
    expect(rows).toMatchObject([
      { name: 'ECE 210', todo: 1, materials: 1, weekMinutes: 0 },
      { name: 'Statics', todo: 0, materials: 0, weekMinutes: 30 },
    ]);
  });
});
