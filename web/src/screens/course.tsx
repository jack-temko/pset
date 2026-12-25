import { useMemo } from 'react';
import { useNavigate, useParams } from 'react-router-dom';

import { get, viewOf } from '@/api/client';
import type { Totals } from '@/api/gen/spend';
import { blockedBy, blockedText } from '@/data/actions';
import { courseData } from '@/data/course';
import {
  costSpark,
  readSpendDays,
  readStudyDays,
  studyDays,
} from '@/data/days';
import { courseActions } from '@/data/course-actions';
import { useLiveData } from '@/data/live';
import { memoryActions } from '@/data/memories';
import { useNow } from '@/data/now';
import { useRead } from '@/data/read';
import {
  conditionsList,
  courseDef,
  incidentsList,
  materialsOf,
  memoriesOf,
  readsOf,
  setsOf,
  useList,
  useThing,
} from '@/data/resources';
import { monthStart } from '@/data/settings';
import { sayDid } from '@/data/undo';
import { Course } from '@/units/course';

import { Frame } from './frame';
import {
  ASSIGNMENTS,
  filtered,
  HOME,
  MATERIALS,
  MEMORIES,
  setHref,
  SETTINGS,
} from './hrefs';

/** What the course cost, this month and in all. It can't fail the page: a
 *  cost that can't be read leaves the figures at nothing. */
const readSpend = async () => ({
  month: await get<Totals>(
    `/api/spend?since=${encodeURIComponent(monthStart())}`,
  ),
  allTime: await get<Totals>('/api/spend'),
});

/** The course page on the new backend: everything on it is the store's, so a
 *  material's reading in counts up as it happens. */
export function CourseScreen() {
  const { id = '' } = useParams();
  // A course is its own page: nothing half typed carries to another.
  return <CoursePage key={id} id={id} />;
}

function CoursePage({ id }: { id: string }) {
  useLiveData();
  const now = useNow();
  const navigate = useNavigate();
  const course = useThing(courseDef, id);
  const sets = useList(setsOf(id));
  const materials = useList(materialsOf(id));
  const reads = useList(readsOf(id));
  const memories = useList(memoriesOf(id));
  const incidents = useList(incidentsList);
  const [spend] = useRead(readSpend);
  // Waited for with the rest, so nothing arrives late; one that can't be
  // read is empty.
  const [study] = useRead(() => readStudyDays(id));
  const [costs] = useRead(() => readSpendDays(id));

  const data = useMemo(
    () =>
      course.state === 'ready' &&
      sets.state === 'ready' &&
      materials.state === 'ready' &&
      reads.state === 'ready' &&
      spend.state !== 'loading' &&
      study.state !== 'loading' &&
      costs.state !== 'loading'
        ? courseData(
            course.value,
            sets.items,
            materials.items,
            reads.items,
            // Why something failed is a detail of its row: the row says it
            // failed even when the reason could not be read.
            incidents.state === 'ready' ? incidents.items : [],
            spend.state === 'ready' ? spend.value : undefined,
            // Memories are at the foot: failing to read them fails nothing.
            memories.state === 'ready' ? memories.items : [],
            {
              study:
                study.state === 'ready'
                  ? studyDays(study.value, [course.value])
                  : [],
              costSpark: costSpark(
                costs.state === 'ready' ? costs.value : { days: [] },
              ),
            },
          )
        : undefined,
    [course, sets, materials, reads, incidents, spend, memories, study, costs],
  );

  const conditions = useList(conditionsList);
  const blocked =
    conditions.state === 'ready'
      ? blockedBy('material.add', conditions.items)
      : undefined;

  const actions = courseActions(
    {
      courseId: id,
      courseName: data?.name,
      nameOf: (x) =>
        data?.sets.find((s) => s.id === x)?.name ??
        data?.materials.find((m) => m.id === x)?.name ??
        'it',
      assignmentOf: (x) =>
        reads.state === 'ready'
          ? reads.items.find((r) => r.id === x)?.assignment
          : undefined,
      onSet: (setId) => void navigate(setHref(id, setId)),
      onSettings: () => void navigate(SETTINGS),
      onRemoved: () => void navigate(HOME),
    },
    sayDid,
  );

  const removed =
    course.state === 'gone' ||
    (course.state === 'ready' && course.value.removedAt !== undefined);
  const failed = removed
    ? {
        ...viewOf('request.gone'),
        what: 'That course isn’t there.',
        why: 'It was removed, or the link is out of date.',
        fix: undefined,
      }
    : [course, sets, materials, reads]
        .flatMap((s) => (s.state === 'failed' ? [s.error] : []))
        .at(0);
  const known = {
    today: now,
    workHref: filtered(ASSIGNMENTS, { course: id }),
    textbooksHref: filtered(MATERIALS, { course: id, state: 'textbooks' }),
    materialsHref: filtered(MATERIALS, { course: id, state: 'materials' }),
    actions,
    memoryActions: memoryActions(
      id,
      (x) => data?.memories.find((y) => y.id === x)?.text,
    ),
    memoriesHref: filtered(MEMORIES, { course: id }),
    cantAdd: blocked && blockedText(blocked),
    // Nothing to try again on a course that isn't there.
    onRetry: removed
      ? undefined
      : () => {
          window.location.reload();
        },
  };
  return (
    <Frame title={data?.name}>
      {failed ? (
        <Course {...known} loading name={data?.name} failed={failed} />
      ) : data === undefined ? (
        <Course
          {...known}
          loading
          name={course.state === 'ready' ? course.value.name : undefined}
        />
      ) : (
        <Course {...known} course={data} />
      )}
    </Frame>
  );
}
