import { defineExamples } from '@/design/examples';
import { ListPage } from './index';
import {
  COURSE_LIST,
  MANY,
  MANY_SETS,
  MATERIAL_LIST,
  MEMORIES,
  TODAY,
  WORK,
  WORK_SETS,
} from './sample';
import spec from './spec';

const view = (p: Partial<Parameters<typeof ListPage>[0]> = {}) => (
  <ListPage
    kind={(p.page ?? WORK).kind}
    page={WORK}
    today={TODAY}
    courseHref={() => '#'}
    {...p}
  />
);

const LONG =
  'Electromagnetics and the physics of electrical machines, lecture notes, week 6: magnetic circuits';

export default defineExamples(spec, ListPage, {
  states: {
    filtered: () => view({ initial: { course: 'ECE 210', state: 'done' } }),
    'all-courses': () => view(),
    'no-matches': () => view({ initial: { query: 'thermal' } }),
    'nothing-to-do': () =>
      view({
        page: {
          kind: 'work',
          items: WORK_SETS.filter((s) => s.finished !== undefined),
        },
      }),
    many: () => view({ page: MANY, initial: { state: 'done' } }),
    memories: () => view({ page: MEMORIES }),
    courses: () => view({ page: COURSE_LIST }),
    materials: () => view({ page: MATERIAL_LIST }),
    failed: () =>
      view({
        failed: {
          what: "PSet isn't answering",
          why: 'The program may have stopped.',
          fix: 'Start PSet again, then try again.',
        },
      }),
  },
  stress: () =>
    view({
      page: {
        kind: 'work',
        items: MANY_SETS.map((s, i) =>
          i % 7 === 0
            ? {
                ...s,
                name: `${LONG} (${String(i)})`,
                course:
                  'Electromagnetics and the physics of electrical machines',
              }
            : s,
        ),
      },
      initial: { state: 'done' },
    }),
});
