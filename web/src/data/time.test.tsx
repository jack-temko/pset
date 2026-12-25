import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Stretch } from '@/api/gen/study';

import { GRACE_MS, IDLE_MS, useStudyTime, type Doing } from './time';

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

let doing: Doing | undefined;
let root: Root;
const sent: Stretch[] = [];
const long = (s: Stretch) =>
  (Date.parse(s.ended) - Date.parse(s.started)) / 1000;

function Page() {
  useStudyTime('c1', () => doing);
  return null;
}
const pass = (ms: number) => {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
};
const press = () => {
  window.dispatchEvent(new Event('pointerdown'));
};

beforeEach(() => {
  vi.useFakeTimers();
  sent.length = 0;
  vi.stubGlobal(
    'fetch',
    vi.fn((_: string, init: { body: string }) => {
      sent.push(JSON.parse(init.body) as Stretch);
      return Promise.resolve(new Response(null, { status: 204 }));
    }),
  );
  doing = { kind: 'homework', questionId: 'q1' };
  root = createRoot(document.createElement('div'));
  act(() => {
    root.render(<Page />);
  });
});
afterEach(() => {
  act(() => {
    root.unmount();
  });
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('study time', () => {
  it('sends the stretch going each half-minute, under one id', () => {
    pass(30_000);
    press();
    pass(30_000);
    expect(sent.map(long)).toEqual([30, 60]);
    expect(new Set(sent.map((s) => s.id)).size).toBe(1);
    expect(sent[0]).toMatchObject({
      courseId: 'c1',
      kind: 'homework',
      questionId: 'q1',
    });
  });

  it('starts another as the student moves to another problem, or the book', () => {
    pass(10_000);
    doing = { kind: 'homework', questionId: 'q2' };
    pass(10_000);
    doing = { kind: 'reading' };
    pass(1_000);
    expect(sent.map((s) => s.questionId)).toEqual(['q1', 'q2']);
    expect(new Set(sent.map((s) => s.id)).size).toBe(2);
  });

  it('stops a minute after the last sign of a student who left', () => {
    doing = { kind: 'reading' };
    pass(1_000);
    press();
    pass(IDLE_MS.reading + 10_000);
    const last = sent[sent.length - 1];
    expect(long(last)).toBeLessThanOrEqual(GRACE_MS / 1000 + 1);
    const n = sent.length;
    pass(600_000);
    expect(sent).toHaveLength(n);
  });

  it('counts nothing with nothing open', () => {
    act(() => {
      root.unmount();
    });
    sent.length = 0;
    doing = undefined;
    root = createRoot(document.createElement('div'));
    act(() => {
      root.render(<Page />);
    });
    pass(60_000);
    expect(sent).toEqual([]);
  });
});
