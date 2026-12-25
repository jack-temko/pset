import { get } from '@/api/client';
import type { Course } from '@/api/gen/course';
import type { Days as SpendDays } from '@/api/gen/spend';
import type { Days } from '@/api/gen/study';
import type { StudyDay } from '@/units/heatmap';
import { addDays, dayKey, mondayOf, studyDay } from '@/units/heatmap/day';
import { WEEKS } from '@/units/home/options';

/** Study and spend by day, for the heatmap, the week's bars and the small
 *  charts. A day is the student's: it ends at 4 am where they are. */

/** The days a small chart draws. */
export const SPARK_DAYS = 14;

const query = (since: Date, courseId: string | undefined) =>
  new URLSearchParams({
    since: dayKey(since),
    tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
    ...(courseId === undefined ? {} : { courseId }),
  }).toString();

/** Study by day since the heatmap's first Monday, one course's or all. */
export const readStudyDays = (
  courseId?: string,
  now = new Date(),
): Promise<Days> =>
  get<Days>(
    `/api/time/days?${query(
      addDays(mondayOf(studyDay(now)), -7 * WEEKS),
      courseId,
    )}`,
  );

/** What the course cost, a day at a time, for its small chart. */
export const readSpendDays = (
  courseId: string,
  now = new Date(),
): Promise<SpendDays> =>
  get<SpendDays>(
    `/api/spend/days?${query(addDays(studyDay(now), 1 - SPARK_DAYS), courseId)}`,
  );

/** The days as the charts take them, each course by its name now; one that
 *  was removed keeps its time and is called that. */
export const studyDays = (
  { days }: Days,
  courses: readonly Course[],
): StudyDay[] =>
  days.map((d) => ({
    date: d.date,
    courses: d.byCourse.map((c) => ({
      course: courses.find((x) => x.id === c.courseId)?.name ?? 'Removed',
      minutes: c.minutes,
    })),
    questions: d.done,
    left: d.left,
  }));

/** The last days' cost, oldest first, today last: a day that cost nothing
 *  is not on the wire and is nothing here. */
export function costSpark({ days }: SpendDays, now = new Date()): number[] {
  const today = studyDay(now);
  return Array.from({ length: SPARK_DAYS }, (_, i) => {
    const key = dayKey(addDays(today, i + 1 - SPARK_DAYS));
    return days.find((d) => d.date === key)?.cost ?? 0;
  });
}
