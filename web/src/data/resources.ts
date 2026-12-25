import { useEffect, useState, useSyncExternalStore } from 'react';

import { ApiError, get, viewOf } from '@/api/client';
import type { Condition, Conditions } from '@/api/gen/condition';
import type { Course, Courses } from '@/api/gen/course';
import type { Incident, Incidents, Trace } from '@/api/gen/incident';
import type { Material, Materials } from '@/api/gen/material';
import type { Memories, Memory } from '@/api/gen/remember';
import type {
  Detail,
  Find,
  Question,
  Read,
  Reading,
  Reads,
  Set,
  Sets,
} from '@/api/gen/work';

import {
  Store,
  type Held,
  type ListDef,
  type ListState,
  type ThingDef,
  type ThingState,
} from './store';

/**
 * The resources the new backend serves today, and the hooks screens read
 * them through. A new resource (a set, a question, a turn, when tracks 5 and
 * 6 land) is one `ThingDef`, and a `ListDef` per list it appears in: the
 * store's rules are the same for all.
 */

/** The page's one store. Screens on /design use their own sample data. */
export const store = new Store();

// ---- things

export const courseDef: ThingDef<Course> = {
  kind: 'course',
  read: (id) => get<Course>(`/api/courses/${id}`),
};

export const materialDef: ThingDef<Material> = {
  kind: 'material',
  read: (id) => get<Material>(`/api/materials/${id}`),
};

export const setDef: ThingDef<Set> = {
  kind: 'set',
  // A set is read with its questions: there is no read of one alone.
  read: (id) => get<Detail>(`/api/sets/${id}`).then((d) => d.set),
};

export const incidentDef: ThingDef<Incident> = {
  kind: 'incident',
  // An incident is read through its trace: there is no read of one alone.
  read: (id) => get<Trace>(`/api/incidents/${id}`).then((t) => t.incident),
};

// ---- lists

export const coursesList: ListDef<Course> = {
  key: 'courses',
  thing: courseDef,
  read: () => get<Courses>('/api/courses').then((r) => r.courses),
  covers: () => true,
};

/** A course's materials (textbooks and the rest: the screen splits them). */
export const materialsOf = (courseId: string): ListDef<Material> => ({
  key: `materials:${courseId}`,
  thing: materialDef,
  read: () =>
    get<Materials>(`/api/courses/${courseId}/materials`).then(
      (r) => r.materials,
    ),
  covers: (c) => c.courseId === courseId,
});

/** Every course's materials, for Home's counts and the materials page. There
 *  is no route for them all, so each course's are read. */
export const allMaterials: ListDef<Material> = {
  key: 'materials',
  thing: materialDef,
  read: async () => {
    const { courses } = await get<Courses>('/api/courses');
    const each = await Promise.all(
      courses.map((c) => get<Materials>(`/api/courses/${c.id}/materials`)),
    );
    return each.flatMap((r) => r.materials);
  },
  // A course removed or restored takes its materials along.
  covers: () => true,
};

/** Every course's assignments, due soonest first. */
export const allSets: ListDef<Set> = {
  key: 'sets',
  thing: setDef,
  read: () => get<Sets>('/api/sets').then((r) => r.sets),
  covers: () => true,
};

/** A course's assignments. */
export const setsOf = (courseId: string): ListDef<Set> => ({
  key: `sets:${courseId}`,
  thing: setDef,
  read: () => get<Sets>(`/api/courses/${courseId}/sets`).then((r) => r.sets),
  covers: (c) => c.courseId === courseId,
});

/** One read of a set with everything in it, shared by whatever asks for it in
 *  the same moment: its questions, finds and readings each read all of it,
 *  and one step finishing asks for several. A later ask reads again, since
 *  what it waits on may have changed after this one set off. */
const details = new Map<string, Promise<Detail>>();
export function readDetail(setId: string): Promise<Detail> {
  const going = details.get(setId);
  if (going !== undefined) return going;
  const p = new Promise((r) => {
    setTimeout(r, 0);
  }).then(() => {
    details.delete(setId);
    return get<Detail>(`/api/sets/${setId}`);
  });
  details.set(setId, p);
  return p;
}

/** The things of one kind in a set. None has a read of its own: each is
 *  found in the set's. */
function inSet<T extends Held>(
  kind: 'question' | 'find' | 'reading',
  setId: string,
  of: (d: Detail) => T[],
): ListDef<T> {
  return {
    key: `${kind}:${setId}`,
    thing: {
      kind,
      read: async (id) => {
        const one = of(await readDetail(setId)).find((x) => x.id === id);
        if (one === undefined) throw new ApiError(404, viewOf('request.gone'));
        return one;
      },
    },
    read: () => readDetail(setId).then(of),
    covers: (c) => c.setId === setId,
  };
}

/** A set's problems, in order. */
export const questionsOf = (setId: string): ListDef<Question> =>
  inSet('question', setId, (d) => d.questions);
/** Where each was found. */
export const findsOf = (setId: string): ListDef<Find> =>
  inSet('find', setId, (d) => d.finds);
/** How each one's figures read. */
export const readingsOf = (setId: string): ListDef<Reading> =>
  inSet('reading', setId, (d) => d.readings);

const courseMemories = (courseId: string): Promise<Memory[]> =>
  get<Memories>(`/api/courses/${courseId}/memories`).then((r) => r.memories);
async function everyMemory(): Promise<Memory[]> {
  const { courses } = await get<Courses>('/api/courses');
  const each = await Promise.all(courses.map((c) => courseMemories(c.id)));
  return each
    .flat()
    .sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt));
}
/** A memory has no read of its own: it is found in a list that holds it. */
function memoryDef(all: () => Promise<Memory[]>): ThingDef<Memory> {
  return {
    kind: 'memory',
    read: async (id) => {
      const one = (await all()).find((m) => m.id === id);
      if (one === undefined) throw new ApiError(404, viewOf('request.gone'));
      return one;
    },
  };
}

/** A course's assignment sheets not added yet: being read, or waiting for the
 *  student. There is no read of one alone, so one is found in its course's. */
export const readsOf = (courseId: string): ListDef<Read> => {
  const read = () =>
    get<Reads>(`/api/courses/${courseId}/reads`).then((r) => r.reads);
  return {
    key: `reads:${courseId}`,
    thing: {
      kind: 'read',
      read: async (id) => {
        const one = (await read()).find((r) => r.id === id);
        if (one === undefined) throw new ApiError(404, viewOf('request.gone'));
        return one;
      },
    },
    read,
    covers: (c) => c.courseId === courseId,
  };
};

/** What PSet depends on, and whether each holds. */
export const conditionsList: ListDef<Condition> = {
  key: 'conditions',
  thing: {
    kind: 'condition',
    read: async (id) => {
      const { conditions } = await get<Conditions>('/api/conditions');
      const one = conditions.find((c) => c.id === id);
      if (one === undefined) throw new ApiError(404, viewOf('request.gone'));
      return one;
    },
  },
  read: () => get<Conditions>('/api/conditions').then((r) => r.conditions),
  covers: () => true,
};

/** What PSet remembers for a course, newest first. */
export const memoriesOf = (courseId: string): ListDef<Memory> => ({
  key: `memories:${courseId}`,
  thing: memoryDef(() => courseMemories(courseId)),
  read: () => courseMemories(courseId),
  covers: (c) => c.courseId === courseId,
});

/** Every course's memories, newest first. There is no route for them all. */
export const allMemories: ListDef<Memory> = {
  key: 'memories',
  thing: memoryDef(everyMemory),
  read: everyMemory,
  covers: () => true,
};

/** Settings' list: what is open, then what resolved in the last week. */
export const incidentsList: ListDef<Incident> = {
  key: 'incidents',
  thing: incidentDef,
  read: () => get<Incidents>('/api/incidents').then((r) => r.incidents),
  covers: () => true,
};

// ---- hooks

/** One thing, kept live while the component is on screen. Pass the same
 *  def each render (a module constant). */
export function useThing<T extends Held>(
  def: ThingDef<T>,
  id: string,
  s: Store = store,
): ThingState<T> {
  useEffect(() => s.watchThing(def, id), [s, def, id]);
  return useSyncExternalStore(s.subscribe, () => s.thing<T>(def.kind, id));
}

/** Several things of a kind, kept live while on screen, in the order asked.
 *  For what can't be a hook each, such as a tab per material. */
export function useThings<T extends Held>(
  def: ThingDef<T>,
  ids: readonly string[],
  s: Store = store,
): readonly ThingState<T>[] {
  const key = ids.join(' ');
  useEffect(() => {
    const stops = ids.map((id) => s.watchThing(def, id));
    return () => {
      for (const stop of stops) stop();
    };
    // oxlint-disable-next-line react-hooks/exhaustive-deps -- the key stands for the ids
  }, [s, def, key]);
  // The same array while nothing in it changed, or React would never settle.
  const [held] = useState<{ last: readonly ThingState<T>[] }>(() => ({
    last: [],
  }));
  return useSyncExternalStore(s.subscribe, () => {
    const now = ids.map((id) => s.thing<T>(def.kind, id));
    if (
      now.length !== held.last.length ||
      now.some((t, i) => t !== held.last[i])
    ) {
      held.last = now;
    }
    return held.last;
  });
}

/** One list, and every thing in it, kept live while on screen. Pass the
 *  same def each render (a module constant, or memoized). */
export function useList<T extends Held>(
  def: ListDef<T>,
  s: Store = store,
): ListState<T> {
  const { key } = def;
  // The key names the list: a def made again each render is the same list.
  // oxlint-disable-next-line react-hooks/exhaustive-deps -- the key stands for the def
  useEffect(() => s.watchList(def), [s, key]);
  return useSyncExternalStore(s.subscribe, () => s.list<T>(key));
}
