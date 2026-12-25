import { defineExamples } from '@/design/examples';
import { PLACEHOLDER } from '@/units/list-page/hrefs';
import { Course } from './index';
import {
  ECE,
  EMPTY,
  NOTHING_DUE,
  READING_IN,
  REVIEW,
  STRESS,
  TODAY,
  TROUBLE,
} from './sample';
import spec from './spec';

const view = (p: Partial<Parameters<typeof Course>[0]> = {}) => (
  <Course
    course={ECE}
    name={(p.course ?? ECE).name}
    today={TODAY}
    workHref={PLACEHOLDER.courseWork}
    materialsHref={PLACEHOLDER.courseWork}
    memoriesHref={PLACEHOLDER.memories}
    onRetry={() => undefined}
    {...p}
  />
);

export default defineExamples(spec, Course, {
  states: {
    normal: () => view(),
    'nothing-due': () => view({ course: NOTHING_DUE }),
    empty: () => view({ course: EMPTY }),
    'reading-in': () => view({ course: READING_IN }),
    review: () => view({ course: REVIEW }),
    trouble: () => view({ course: TROUBLE }),
    failed: () =>
      view({
        failed: {
          what: "Couldn't load ECE 210",
          why: "PSet couldn't read this course from your library. Nothing in it was lost.",
          chain: ['course.load'],
        },
      }),
  },
  stress: () => view({ course: STRESS, unfolded: true }),
});
