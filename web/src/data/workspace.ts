import { assets } from '@/api/client';
import type { ContentsEntry, Material } from '@/api/gen/material';
import type { Place } from '@/api/gen/place';
import {
  pageMemory,
  type Memory,
  type Place as Spot,
} from '@/units/material/memory';
import type { Book, Section } from '@/units/material/types';
import * as m from '@/units/workspace/model';

import { currentPlace, keepPlace } from './places';

/** The workspace against the server: what a material is to its pane, and
 *  the two places it remembers (a course's arrangement, a tab's spot). */

const sectionOf = (e: ContentsEntry): Section => ({
  title: e.title,
  page: e.page,
  ...(e.children.length > 0 ? { sections: e.children.map(sectionOf) } : {}),
});

export const bookOf = (
  mat: Material,
  contents: readonly ContentsEntry[] = [],
): Book => ({
  pdfPages: Math.max(1, mat.pageCount),
  runs: mat.pageRuns,
  // The wire says height over width; the pane divides by the width's share.
  aspect: mat.aspect > 0 ? 1 / mat.aspect : 8.5 / 11,
  contents: contents.map(sectionOf),
});

/** A page's picture, by version: a newer version is another picture, so the
 *  browser may keep each for good. */
export const pageImage =
  (versionId: string) =>
  (pdf: number, width: number): string =>
    assets.url(
      `/api/versions/${encodeURIComponent(versionId)}/pages/${String(pdf)}/image?w=${String(width)}`,
    );

const spotName = (
  ownerId: string,
  kind: 'page' | 'zoom',
  tabId: string | undefined,
) => ({ ownerKind: 'material' as const, ownerId, kind, tabId });

/** The page a material was last on, in this tab or any: where a new tab on
 *  it starts. Its places must have been read. */
export const lastPage = (materialId: string, tabId?: string): number =>
  (
    currentPlace(spotName(materialId, 'page', tabId)) ??
    currentPlace(spotName(materialId, 'page', undefined))
  )?.page ?? 1;

/**
 * A material tab's spot, for the pane: exact while the page is open, and on
 * the server for the next visit. The pane asks as it opens, so the material's
 * places must have been read by then.
 */
export function tabMemory(materialId: string, here = pageMemory()): Memory {
  return {
    get: (tabId) => {
      const held = here.get(tabId);
      if (held !== undefined) return held;
      const spot =
        currentPlace(spotName(materialId, 'page', tabId)) ??
        currentPlace(spotName(materialId, 'page', undefined));
      const zoom =
        currentPlace(spotName(materialId, 'zoom', tabId)) ??
        currentPlace(spotName(materialId, 'zoom', undefined));
      if (spot === undefined && zoom === undefined) return undefined;
      return {
        at: (spot?.page ?? 1) - 1 + (spot?.down ?? 0),
        zoom: zoom?.zoom ?? 1,
        page: spot?.page,
      };
    },
    set: (tabId, next: Spot) => {
      const was = here.get(tabId);
      here.set(tabId, next);
      const at = Math.max(0, next.at);
      if (was?.at !== next.at) {
        const page = Math.floor(at) + 1;
        keepPlace({
          ...spotName(materialId, 'page', tabId),
          page,
          down: at - Math.floor(at),
        });
      }
      if (was?.zoom !== next.zoom) {
        keepPlace({ ...spotName(materialId, 'zoom', tabId), zoom: next.zoom });
      }
    },
  };
}

// ---- the arrangement

/** What is open, as the server keeps it for the course. A tab's page is not
 *  here: it is the tab's own spot. */
export const keepSides = (courseId: string, st: m.State): void => {
  keepPlace({
    ownerKind: 'course',
    ownerId: courseId,
    kind: 'sides',
    split: st.split,
    sides: ([0, 1] as const).map((s) => ({
      tabs: st.sides[s].map((t) => ({
        id: t.id,
        kind: t.kind,
        ...(t.ref === '' ? {} : { thingId: t.ref }),
      })),
      open: st.open[s] ?? '',
    })),
  });
};

/** The arrangement a course was left in. A tab on something that is gone
 *  (`there` says no) is left out, and its side opens on the next. */
export function sidesOf(
  place: Place | undefined,
  there: (kind: m.TabKind, id: string) => boolean,
  pageOf: (materialId: string, tabId: string) => number,
): m.State {
  const sides = ([0, 1] as const).map((s) =>
    (place?.sides?.[s]?.tabs ?? []).flatMap((t): m.Tab[] => {
      const ref = t.thingId ?? '';
      if (!there(t.kind, ref)) return [];
      return [
        {
          id: t.id,
          kind: t.kind,
          ref,
          ...(t.kind === 'material' ? { page: pageOf(ref, t.id) } : {}),
        },
      ];
    }),
  );
  const [left = [], right = []] = sides;
  const openOf = (tabs: readonly m.Tab[], s: number) =>
    tabs.find((t) => t.id === place?.sides?.[s]?.open)?.id ??
    tabs.at(0)?.id ??
    null;
  const open = [openOf(left, 0), openOf(right, 1)] as const;
  const recent = (tabs: readonly m.Tab[], o: string | null) => [
    ...tabs.map((t) => t.id).filter((id) => id !== o),
    ...(o === null ? [] : [o]),
  ];
  const ids = [...left, ...right].map((t) => Number(t.id.slice(1)));
  const split = place?.split ?? 0.5;
  return {
    sides: [left, right],
    open,
    recent: [recent(left, open[0]), recent(right, open[1])],
    split: split > 0 && split < 1 ? split : 0.5,
    next: Math.max(0, ...ids.filter((n) => Number.isFinite(n))) + 1,
  };
}

/** What a link into the workspace asks for. */
export interface Asked {
  set?: string;
  material?: string;
  page?: number;
}

/** The arrangement after following a link: a thing that is open is shown
 *  where it is; a set not open gets its material beside it (S7), and a
 *  material not open the workspace to itself (course-d5). */
export function opened(
  st: m.State,
  asked: Asked,
  beside: { ref: string; page: number } | undefined,
): m.State {
  if (asked.set !== undefined) {
    const have = m.holding(st, 'set', asked.set);
    return have ? m.select(st, have.id) : m.openSet(asked.set, beside, st);
  }
  if (asked.material !== undefined) {
    const have = m.holding(st, 'material', asked.material);
    if (have === undefined) {
      return m.openMaterial(
        asked.material,
        asked.page ?? lastPage(asked.material),
        st,
      );
    }
    const shown = m.select(st, have.id);
    return asked.page === undefined
      ? shown
      : m.setPage(shown, have.id, asked.page);
  }
  return st;
}
