import { get } from '@/api/client';
import type { Course } from '@/api/gen/course';
import type { Material } from '@/api/gen/material';
import type { Settings } from '@/api/gen/settings';
import type { Days, Week } from '@/api/gen/study';
import type { Set } from '@/api/gen/work';
import { courseHref, setHref } from '@/screens/hrefs';
import type { CourseSummary, HomeSet } from '@/units/assignment-row/lists';
import { parseDueDate } from '@/units/set-line/dates';

import { readStudyDays } from './days';
import { weekStart } from './settings';

/** Home against the server: its lists come from the store; what nothing
 *  announces (the name, the week's minutes) is read as it opens. */
export interface HomeReads {
  name: string;
  week: Week;
  days: Days;
}

const NO_TIME: Week = {
  homework: 0,
  reading: 0,
  asking: 0,
  total: 0,
  byCourse: [],
};

/** None of these reads can fail Home: a greeting with no name and rows with no
 *  minutes are still Home (home-d22). */
export async function readHome(): Promise<HomeReads> {
  const [settings, week, days] = await Promise.allSettled([
    get<Settings>('/api/settings'),
    get<Week>(`/api/time?since=${encodeURIComponent(weekStart())}`),
    readStudyDays(),
  ]);
  return {
    name: settings.status === 'fulfilled' ? settings.value.profile.name : '',
    week: week.status === 'fulfilled' ? week.value : NO_TIME,
    days: days.status === 'fulfilled' ? days.value : { days: [] },
  };
}

/** Nothing left to do in it: turned in, or every problem done. One with no
 *  problems yet is still to do. */
export const isFinished = (s: Set): boolean =>
  s.turnedInAt !== undefined || (s.total > 0 && s.done >= s.total);

/** A set's due date as a local calendar date; none when it has none. */
export const dueOf = (s: Set): Date | undefined =>
  s.due === '' ? undefined : parseDueDate(s.due);

/** Minutes left at the student's pace, once PSet has learned it. */
export const minutesLeftOf = (s: Set): number | undefined =>
  s.estimate === undefined || isFinished(s)
    ? undefined
    : Math.max(1, Math.round(s.estimate.seconds / 60));

/** The assignments still to do, as Home lists them. One whose course is not
 *  in the store yet waits for it: the two lists arrive apart. */
export function homeSets(
  sets: readonly Set[],
  courses: readonly Course[],
): HomeSet[] {
  const names = new Map(courses.map((c) => [c.id, c.name]));
  return sets.flatMap((s) => {
    const course = names.get(s.courseId);
    if (course === undefined || isFinished(s)) return [];
    return [
      {
        id: s.id,
        set: s.title,
        course,
        href: setHref(s.courseId, s.id),
        courseHref: courseHref(s.courseId),
        done: s.done,
        total: s.total,
        minutesLeft: minutesLeftOf(s),
        due: dueOf(s),
        openedAt: s.openedAt === undefined ? undefined : new Date(s.openedAt),
      },
    ];
  });
}

/** The courses as rows: what is still to do, the materials, this week. */
export function courseRows(
  courses: readonly Course[],
  sets: readonly Set[],
  materials: readonly Material[],
  week: Week,
): (CourseSummary & { id: string })[] {
  return courses.map((c) => ({
    id: c.id,
    name: c.name,
    href: courseHref(c.id),
    todo: sets.filter((s) => s.courseId === c.id && !isFinished(s)).length,
    materials: materials.filter((m) => m.courseId === c.id).length,
    weekMinutes: week.byCourse.find((w) => w.courseId === c.id)?.minutes ?? 0,
  }));
}
