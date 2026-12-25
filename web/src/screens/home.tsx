import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';

import { courseRows, homeSets, readHome } from '@/data/home';
import { useLiveData } from '@/data/live';
import { useNow } from '@/data/now';
import { useRead } from '@/data/read';
import { allMaterials, allSets, coursesList, useList } from '@/data/resources';
import { act } from '@/data/said';
import { Home } from '@/units/home';

import { Frame } from './frame';
import { ASSIGNMENTS, courseHref, COURSES } from './hrefs';

/** Gap 13: no read of study by day yet, so the heatmap, the bars and the
 *  sparklines are empty rather than made up. */
const NO_STUDY = [] as const;

/**
 * Home on the new backend: the Home unit, given what the store holds. A set
 * finished or a course renamed in another tab shows here as it happens; the
 * name and the week's minutes are read once as it opens.
 */
export function HomeScreen() {
  return (
    <Frame>
      <HomePage />
    </Frame>
  );
}

function HomePage() {
  useLiveData();
  const now = useNow();
  const navigate = useNavigate();
  const courses = useList(coursesList);
  const sets = useList(allSets);
  const materials = useList(allMaterials);
  const [reads] = useRead(readHome);

  const all = useMemo(
    () =>
      courses.state === 'ready' &&
      sets.state === 'ready' &&
      materials.state === 'ready' &&
      reads.state === 'ready'
        ? {
            name: reads.value.name,
            sets: homeSets(sets.items, courses.items),
            courses: courseRows(
              courses.items,
              sets.items,
              materials.items,
              reads.value.week,
            ),
          }
        : undefined,
    [courses, sets, materials, reads],
  );

  const known = { now, workHref: ASSIGNMENTS, coursesHref: COURSES };
  const failed = [courses, sets, materials].find((l) => l.state === 'failed');
  if (failed?.state === 'failed') {
    return (
      <Home
        {...known}
        loading
        failed={failed.error}
        onRetry={() => {
          window.location.reload();
        }}
      />
    );
  }
  if (all === undefined) return <Home {...known} loading />;
  return (
    <Home
      {...known}
      {...all}
      study={NO_STUDY}
      onAddCourse={(name) => {
        void act('course.add', { name }).then((done) => {
          if (done?.id !== undefined) void navigate(courseHref(done.id));
        });
      }}
    />
  );
}
