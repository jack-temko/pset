import { useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';

import { materialRow, setRow } from '@/data/course';
import { courseActions } from '@/data/course-actions';
import { courseRows, readHome } from '@/data/home';
import { useLiveData } from '@/data/live';
import { useNow } from '@/data/now';
import { useRead } from '@/data/read';
import {
  allMaterials,
  allSets,
  coursesList,
  incidentsList,
  useList,
} from '@/data/resources';
import { sayDid } from '@/data/undo';
import { ListPage } from '@/units/list-page';
import type { PageData } from '@/units/list-page/sample';

import { Frame } from './frame';
import { courseHref } from './hrefs';

type Kind = 'work' | 'courses' | 'materials';

const TITLE: Record<Kind, string> = {
  work: 'Assignments',
  courses: 'Courses',
  materials: 'Materials',
};

/** The list page on the new backend: every assignment, course or material,
 *  starting from the filters in the address that "Show all" gave it. */
export function ListScreen({ kind }: { kind: Kind }) {
  return (
    <Frame title={TITLE[kind]}>
      {/* One list is not another: nothing typed carries over. */}
      <List key={kind} kind={kind} />
    </Frame>
  );
}

function List({ kind }: { kind: Kind }) {
  useLiveData();
  const now = useNow();
  const [query] = useSearchParams();
  const courses = useList(coursesList);
  const sets = useList(allSets);
  const materials = useList(allMaterials);
  const incidents = useList(incidentsList);
  const [reads] = useRead(readHome);

  const page = useMemo((): PageData | undefined => {
    if (
      courses.state !== 'ready' ||
      sets.state !== 'ready' ||
      materials.state !== 'ready' ||
      reads.state !== 'ready'
    ) {
      return undefined;
    }
    const names = new Map(courses.items.map((c) => [c.id, c.name]));
    if (kind === 'courses') {
      return {
        kind,
        items: courseRows(
          courses.items,
          sets.items,
          materials.items,
          reads.value.week,
        ).map((c) => ({ ...c, course: c.name })),
      };
    }
    if (kind === 'work') {
      return {
        kind,
        items: sets.items.flatMap((s) => {
          const course = names.get(s.courseId);
          if (course === undefined) return [];
          const row = setRow(s);
          return [
            {
              ...row,
              course,
              courseId: s.courseId,
              finished:
                s.turnedInAt === undefined
                  ? row.finished === true || undefined
                  : new Date(s.turnedInAt),
            },
          ];
        }),
      };
    }
    const why = incidents.state === 'ready' ? incidents.items : [];
    return {
      kind,
      items: materials.items.flatMap((m) => {
        const course = names.get(m.courseId);
        return course === undefined
          ? []
          : [{ ...materialRow(m, why), course, courseId: m.courseId }];
      }),
    };
  }, [kind, courses, sets, materials, incidents, reads]);

  const course = query.get('course') ?? undefined;
  const state = query.get('state') ?? undefined;
  // Held between renders: the page starts over when its filters are new.
  const initial = useMemo(
    () => ({
      ...(course === undefined ? {} : { course }),
      ...(state === undefined ? {} : { state }),
    }),
    [course, state],
  );
  const failed = [courses, sets, materials]
    .flatMap((l) => (l.state === 'failed' ? [l.error] : []))
    .at(0);
  const actions = courseActions(
    {
      nameOf: (id) => {
        const it = page?.items.find((i) => i.id === id);
        return it !== undefined && 'name' in it ? it.name : 'it';
      },
    },
    sayDid,
  );
  const known = {
    kind,
    initial,
    today: now,
    courseHref,
    actions,
    failed,
    onRetry: () => {
      window.location.reload();
    },
  };
  return page === undefined ? (
    <ListPage {...known} loading />
  ) : (
    <ListPage {...known} page={page} />
  );
}
