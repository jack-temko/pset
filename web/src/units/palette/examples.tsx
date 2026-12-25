import { defineExamples } from '@/design/examples';

import { Palette } from './index';
import { BLOCKED, ITEMS } from './sample';
import spec from './spec';

const noop = () => undefined;
const LONG =
  'Electromagnetics and the physics of electrical machines, lecture notes, week 6: magnetic circuits';

const show = (p: Partial<Parameters<typeof Palette>[0]> = {}) => (
  <Palette items={ITEMS} floating={false} onPick={noop} onClose={noop} {...p} />
);

export default defineExamples(spec, Palette, {
  states: {
    open: () => show(),
    typed: () => show({ startQuery: 'prob' }),
    blocked: () => show({ items: BLOCKED }),
    none: () => show({ startQuery: 'thermal' }),
  },
  stress: () =>
    show({
      items: [
        ...ITEMS,
        ...Array.from({ length: 40 }, (_, i) => ({
          id: `l${String(i)}`,
          label: `${LONG} (${String(i + 1)})`,
          note: LONG,
          group: 'Materials',
        })),
      ],
    }),
});
