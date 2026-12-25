import { describe, expect, it } from 'vitest';

import { ACTIONS } from '@/api/gen/actions';

import { capsOf, KEYS } from './shortcuts';

describe('shortcuts', () => {
  it.each(['home', 'course', 'work'] as const)(
    'never give two things on %s one key',
    (screen) => {
      const all = [
        ...Object.values(KEYS.everywhere),
        ...Object.values(KEYS[screen]),
      ];
      expect(all.filter((k, i) => all.indexOf(k) !== i)).toEqual([]);
    },
  );

  it('give way to none the catalog names differently', () => {
    const catalog: Record<string, { key?: string } | undefined> = ACTIONS;
    for (const screen of [KEYS.home, KEYS.course, KEYS.work]) {
      for (const [id, key] of Object.entries(screen)) {
        const theirs = catalog[id]?.key;
        if (theirs !== undefined) expect([id, theirs]).toEqual([id, key]);
      }
    }
  });

  it('are drawn as their caps, a plus sign included', () => {
    expect(capsOf('shift+x')).toEqual(['Shift', 'X']);
    expect(capsOf('+')).toEqual(['+']);
    expect(capsOf('[')).toEqual(['[']);
  });
});
