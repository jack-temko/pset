import type { Memory as Wire } from '@/api/gen/remember';
import type { ActionId, ActionInputs } from '@/api/gen/actions';
import { dayKey } from '@/units/heatmap/day';
import type { Memory, MemoryActions } from '@/units/memory';

import { act } from './said';

/** A memory as its row shows it. The chat it was saved in opens with Ask
 *  (track 6); until then it has no link. */
export const memoryRow = (m: Wire): Memory => ({
  id: m.id,
  text: m.text,
  source: m.source,
  // Its date is the student's own day, not the server's.
  at: dayKey(new Date(m.createdAt)),
  fresh: !m.kept,
});

const took = async <A extends ActionId>(id: A, input: ActionInputs[A]) =>
  (await act(id, input)) !== undefined;

/** What is done to memories. A course is needed only to add one. */
export function memoryActions(
  courseId: string | undefined,
  textOf: (id: string) => string | undefined,
): MemoryActions {
  return {
    add: (text) =>
      courseId === undefined
        ? Promise.resolve(false)
        : took('memory.add', { courseId, text }),
    save: (id, text) => took('memory.edit', { id, text }),
    keep: (id) => void act('memory.keep', { id }),
    forget: (id) => {
      const text = textOf(id);
      void act(
        'memory.remove',
        { id },
        text === undefined ? 'Forgot it.' : `Forgot “${short(text)}”.`,
      );
    },
  };
}

/** A memory can be paragraphs; the toast names it by its start. */
export function short(text: string, most = 60): string {
  const line = text.replace(/\s+/g, ' ').trim();
  if (line.length <= most) return line;
  const cut = line.slice(0, most);
  const at = cut.lastIndexOf(' ');
  return `${cut.slice(0, at > most / 2 ? at : most)}…`;
}
