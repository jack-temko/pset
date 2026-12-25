import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Material } from '@/api/gen/material';
import type { Place } from '@/api/gen/place';
import { pageLabel, pdfOf } from '@/units/material/types';
import * as m from '@/units/workspace/model';

import { resetPlacesForTest } from './places';
import { bookOf, lastPage, opened, sidesOf, tabMemory } from './workspace';

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.resolve(new Response('{}'))),
  );
});
afterEach(() => {
  resetPlacesForTest();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const place = (over: Partial<Place>): Place => ({
  id: 'p',
  seq: 1,
  ownerKind: 'course',
  ownerId: 'c1',
  group: 'layout',
  kind: 'sides',
  ...over,
});
const saved = place({
  split: 0.4,
  sides: [
    {
      tabs: [
        { id: 't1', kind: 'material', thingId: 'book' },
        { id: 't4', kind: 'material', thingId: 'notes' },
      ],
      open: 't4',
    },
    { tabs: [{ id: 't2', kind: 'set', thingId: 'ps4' }], open: 't2' },
  ],
});
const all = () => true;

describe('a course’s arrangement', () => {
  it('comes back as it was left, each tab on its own page', () => {
    const st = sidesOf(saved, all, (id) => (id === 'book' ? 112 : 3));
    expect(st.sides[0].map((t) => t.page)).toEqual([112, 3]);
    expect(st.open).toEqual(['t4', 't2']);
    expect(st.split).toBe(0.4);
    // A tab opened next takes no id one of these has.
    expect(m.add(st, 0, { kind: 'set', ref: 'x' }).open[0]).toBe('t5');
  });

  it('leaves out what is gone, and opens the side on what is left', () => {
    const st = sidesOf(
      saved,
      (_, id) => id === 'book',
      () => 1,
    );
    expect(st.sides.map((s) => s.length)).toEqual([1, 0]);
    expect(st.open).toEqual(['t1', null]);
  });

  it('is empty where nothing was kept', () => {
    expect(sidesOf(undefined, all, () => 1)).toEqual(m.emptyState());
  });
});

describe('a link into the workspace', () => {
  const st = () => sidesOf(saved, all, () => 1);

  it('shows a set that is open where it is', () => {
    const next = opened(st(), { set: 'ps4' }, undefined);
    expect(next.sides).toEqual(st().sides);
    expect(next.open[1]).toBe('t2');
  });

  it('opens a set that is not beside its material, and nothing else', () => {
    const next = opened(st(), { set: 'ps5' }, { ref: 'book', page: 95 });
    expect(next.sides.map((s) => s.map((t) => t.ref))).toEqual([
      ['book'],
      ['ps5'],
    ]);
    expect(next.sides[0][0].page).toBe(95);
    expect(next.split).toBe(0.4);
  });

  it('opens a set alone when nothing goes with it', () => {
    const next = opened(m.emptyState(), { set: 'ps5' }, undefined);
    expect(m.foldedSide(next)).toBe(0);
  });

  it('gives a material the workspace, and turns an open one to its page', () => {
    expect(
      opened(st(), { material: 'lab', page: 7 }, undefined).sides.map((s) =>
        s.map((t) => t.page),
      ),
    ).toEqual([[7], []]);
    const turned = opened(st(), { material: 'book', page: 9 }, undefined);
    expect(turned.open[0]).toBe('t1');
    expect(turned.sides[0][0].page).toBe(9);
  });
});

describe('a material tab’s spot', () => {
  it('is kept for its tab, and starts the next tab on the material', () => {
    tabMemory('book').set('t1', { at: 111.25, zoom: 1.5, page: 112 });
    expect(lastPage('book', 't1')).toBe(112);
    expect(lastPage('book')).toBe(112);
    // Another visit: nothing held here, all of it from the places.
    expect(tabMemory('book').get('t9')).toEqual({
      at: 111.25,
      zoom: 1.5,
      page: 112,
    });
  });

  it('is nothing for a material never opened', () => {
    expect(tabMemory('new').get('t1')).toBeUndefined();
    expect(lastPage('new')).toBe(1);
  });

  it('is written once however often the same spot is told', () => {
    const memory = tabMemory('book');
    memory.set('t1', { at: 4, zoom: 1 });
    memory.set('t1', { at: 4, zoom: 1 });
    vi.advanceTimersByTime(2000);
    expect(vi.mocked(fetch)).toHaveBeenCalledTimes(2);
  });
});

describe('a book from the wire', () => {
  const mat = {
    pageCount: 653,
    aspect: 1.25,
    pageRuns: [
      { from: 1, offset: 12 },
      { from: 97, offset: 11 },
    ],
  } as Material;

  it('is numbered as printed, over a page the scan lost', () => {
    const book = bookOf(mat);
    expect(pageLabel(book, 3)).toBe('PDF 3');
    expect(pageLabel(book, 96)).toBe('p. 84');
    expect(pageLabel(book, 97)).toBe('p. 86');
    expect(pdfOf(book, 85)).toBe(97);
    expect(pdfOf(book, 9999)).toBe(653);
    expect(book.aspect).toBe(0.8);
  });

  it('is numbered as the PDF until PSet has worked it out', () => {
    expect(pageLabel(bookOf({ ...mat, pageRuns: [] }), 7)).toBe('p. 7');
  });
});
