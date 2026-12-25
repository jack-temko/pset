import { afterEach, describe, expect, it, vi } from 'vitest';

import { costSpark, readStudyDays, SPARK_DAYS, studyDays } from './days';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('study by day', () => {
  it('asks from the heatmap’s first Monday, by the student’s own days', async () => {
    const fetched = vi.fn(() =>
      Promise.resolve(new Response('{"days":[]}', { status: 200 })),
    );
    vi.stubGlobal('fetch', fetched);
    // 2 am on a Monday is still Sunday's evening.
    await readStudyDays('c1', new Date(2026, 11, 28, 2));
    const url = String((fetched.mock.calls as unknown[][])[0][0]);
    const q = new URL(url, 'http://x').searchParams;
    const since = new Date(`${q.get('since') ?? ''}T12:00:00`);
    expect(since.getDay()).toBe(1);
    expect(q.get('tz')).toBeTruthy();
    expect(q.get('courseId')).toBe('c1');
  });

  it('names each course as it is called now', () => {
    const [d] = studyDays(
      {
        days: [
          {
            date: '2026-12-25',
            byCourse: [
              { courseId: 'c1', minutes: 40 },
              { courseId: 'gone', minutes: 5 },
            ],
            done: 3,
            left: 8,
          },
        ],
      },
      [{ id: 'c1', seq: 1, name: 'ECE 210', createdAt: '' }],
    );
    expect(d).toEqual({
      date: '2026-12-25',
      courses: [
        { course: 'ECE 210', minutes: 40 },
        { course: 'Removed', minutes: 5 },
      ],
      questions: 3,
      left: 8,
    });
  });
});

describe('spend by day', () => {
  it('fills the days with none, and ends today', () => {
    const line = costSpark(
      {
        days: [
          { date: '2026-12-24', cost: 0.2 },
          { date: '2026-12-25', cost: 0.5 },
        ],
      },
      new Date(2026, 11, 25, 12),
    );
    expect(line).toHaveLength(SPARK_DAYS);
    expect(line.slice(-3)).toEqual([0, 0.2, 0.5]);
  });
});
