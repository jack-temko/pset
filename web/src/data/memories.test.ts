import { describe, expect, it } from 'vitest';

import { memoryRow, short } from './memories';

describe('a memory’s row', () => {
  it('is fresh until the student keeps what Ask saved', () => {
    const m = {
      id: 'm',
      seq: 1,
      courseId: 'c',
      text: 'No PSpice',
      source: 'ask' as const,
      kept: false,
      createdAt: '2026-12-25T12:00:00Z',
    };
    expect(memoryRow(m)).toMatchObject({ source: 'ask', fresh: true });
    expect(memoryRow(m).at).toMatch(/^2026-12-\d\d$/);
    expect(memoryRow({ ...m, kept: true }).fresh).toBe(false);
  });
});

describe('a memory in the toast', () => {
  it('is its start, cut at a word', () => {
    expect(short('No PSpice')).toBe('No PSpice');
    expect(
      short('Describe what you see\nin a figure before using it', 30),
    ).toBe('Describe what you see in a…');
  });
});
