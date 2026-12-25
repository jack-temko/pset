/**
 * The key of every action a screen offers, by screen (C1, C2; A6 left the
 * drafting to the build). Single keys, when the cursor is in no text box;
 * Shift for the ones that take something away. One table, so they are read
 * and corrected in one place, and a test keeps two from sharing a key on
 * one screen.
 */
export const KEYS = {
  everywhere: {
    palette: 'ctrl+k',
    undo: 'ctrl+z',
    home: 'g',
    settings: ',',
  },
  home: { 'course.add': 'c' },
  course: {
    'read.start': 'a',
    'set.add': 'n',
    'material.add': 'm',
    'course.rename': 'r',
    'course.remove': 'shift+x',
  },
  work: {
    'problem.next': 'j',
    'problem.previous': 'k',
    'question.done': 'd',
    'help.hint': 'h',
    'help.walkthrough': 'w',
    'help.answer': 'a',
    'problem.page': 'o',
    'question.edit': 'r',
    'question.point_out': 'l',
    'question.notes': 'n',
    'question.move.up': '[',
    'question.move.down': ']',
    'question.remove': 'x',
    summary: 's',
    'question.add': '+',
    'question.box': 'b',
    'set.edit': 'e',
    'set.turn_in': 't',
    'set.print': 'p',
    'set.remove': 'shift+x',
  },
} as const;

const NAMES: Record<string, string> = {
  ctrl: 'Ctrl',
  shift: 'Shift',
  alt: 'Alt',
  escape: 'Esc',
  enter: 'Enter',
};
const mac = () =>
  typeof navigator !== 'undefined' && navigator.userAgent.includes('Mac');

/** A key as its caps, to draw: "ctrl+k" is Ctrl then K (or ⌘ then K). */
export function capsOf(key: string): string[] {
  // "+" is a key too, and it is also what joins them.
  const parts = key === '+' ? ['+'] : key.split('+');
  return parts.map((p) =>
    p === 'ctrl' && mac() ? '⌘' : (NAMES[p] ?? p.toUpperCase()),
  );
}
