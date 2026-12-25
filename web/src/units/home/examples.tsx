import { defineExamples } from '@/design/examples';
import { sampleStudy } from '@/design/study-sample';
import { PLACEHOLDER } from '@/units/list-page/hrefs';
import { COURSES } from '@/units/assignment-row/lists';
import { SETS, TODAY } from '@/units/assignment-row/sample';
import { Home } from './index';
import spec from './spec';

/** Tuesday evening, so the greeting is the 5pm stretch and a study day is
 *  still the same day. */
const NOW = new Date(
  TODAY.getFullYear(),
  TODAY.getMonth(),
  TODAY.getDate(),
  18,
);
const STUDY = sampleStudy();

const home = (p: Partial<Parameters<typeof Home>[0]> = {}) => (
  <Home
    name="Jack"
    now={NOW}
    pick={0}
    sets={SETS}
    study={STUDY}
    courses={COURSES}
    workHref={PLACEHOLDER.work}
    coursesHref={PLACEHOLDER.courses}
    {...p}
  />
);

export default defineExamples(spec, Home, {
  states: {
    default: () => home(),
    'first-run': () => home({ name: '', study: [], sets: [], courses: [] }),
    failed: () =>
      home({
        failed: {
          what: "PSet isn't answering",
          why: 'The program may have stopped.',
          fix: 'Start PSet again, then try again.',
        },
      }),
    'no-time': () => home({ name: '', study: [], sets: [] }),
  },
  stress: () =>
    home({
      name: 'Maximilian Alexander Featherstonehaugh',
      sets: [
        {
          set: 'Problem set 4: magnetic circuits, hysteresis and transformer losses, parts A to F',
          course: 'Electromagnetics and the physics of electrical machines',
          due: new Date(2026, 9, 15),
          done: 0,
          total: 999,
        },
      ],
      study: STUDY.map((d) => ({
        ...d,
        questions: (d.questions ?? 0) * 80,
        courses: d.courses.map((c) => ({
          course: 'Electromagnetics and the physics of electrical machines',
          minutes: c.minutes * 40,
        })),
      })),
    }),
});
