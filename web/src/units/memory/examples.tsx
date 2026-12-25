import { defineExamples } from '@/design/examples';
import { PLACEHOLDER } from '@/units/list-page/hrefs';
import { MemoryArea } from './index';
import { SAMPLE } from './sample';
import spec from './spec';

const show = (p: Partial<Parameters<typeof MemoryArea>[0]> = {}) => (
  <MemoryArea memories={SAMPLE} showAllHref={PLACEHOLDER.memories} {...p} />
);

export default defineExamples(spec, MemoryArea, {
  states: {
    'ask-saves': () => show(),
    'from-ask': () => show({ side: 'ask' }),
    empty: () => show({ memories: [] }),
    editing: () => show({ editing: 'm7', side: 'you' }),
  },
  stress: () =>
    show({
      side: 'you',
      memories: Array.from({ length: 12 }, (_, i) => ({
        ...SAMPLE[4],
        id: String(i),
      })),
    }),
});
