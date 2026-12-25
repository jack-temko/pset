import { useState } from 'react';

import { parseDueDate } from '@/units/set-line/dates';

import { Work, type WorkProps } from './index';
import type { WorkSet } from './sets';

let made = 0;

/** What the pane changes of its set while it is open. */
export type Marks = Pick<WorkSet, 'problems' | 'finishedAt' | 'turnedInAt'>;

/** The pane on a set of its own, so the sample can be worked: marking,
 *  adding, moving and turning in all take, and tell `onChange`. The real one
 *  asks the server. */
export function SampleWork({
  set: start,
  onChange,
  ...rest
}: WorkProps & { onChange?: (marks: Marks) => void }) {
  const [set, setSet] = useState(start);
  const now = rest.today ?? new Date();
  const change = (next: WorkSet) => {
    setSet(next);
    onChange?.({
      problems: next.problems,
      finishedAt: next.finishedAt,
      turnedInAt: next.turnedInAt,
    });
  };
  const withProblems = (problems: WorkSet['problems']) => {
    change({ ...set, problems });
  };
  return (
    <Work
      onMark={(id, done) => {
        const problems = set.problems.map((p) =>
          p.id === id ? { ...p, done } : p,
        );
        change({
          ...set,
          problems,
          finishedAt: problems.every((p) => p.done) ? now : undefined,
        });
      }}
      onRemove={(id) => {
        withProblems(set.problems.filter((p) => p.id !== id));
      }}
      onMove={(id, by) => {
        const at = set.problems.findIndex((p) => p.id === id);
        const to = at + by;
        if (to < 0 || to >= set.problems.length) return;
        const next = [...set.problems];
        next.splice(to, 0, ...next.splice(at, 1));
        withProblems(next);
      }}
      onEditProblem={(id, next) => {
        withProblems(
          set.problems.map((p) =>
            p.id === id
              ? {
                  ...p,
                  typed: next,
                  label: next.find ? next.text : p.label,
                  statement: next.find ? p.statement : [{ t: next.text }],
                  found: { status: next.find ? 'queued' : 'ready' },
                }
              : p,
          ),
        );
        return undefined;
      }}
      onNote={(id, lines) => {
        withProblems(
          set.problems.map((p) =>
            p.id === id
              ? {
                  ...p,
                  note:
                    lines.length > 0 ? [{ t: lines.join('\n') }] : undefined,
                }
              : p,
          ),
        );
        return undefined;
      }}
      onAdd={(problems) => {
        withProblems([
          ...set.problems,
          ...problems.map((p) => ({
            id: `new-${String(made++)}`,
            label: p.find ? p.text : String(set.problems.length + 1),
            title: '',
            statement: [{ t: p.text }],
            figures: [],
            parts: [],
            found: p.find
              ? ({ status: 'queued' } as const)
              : ({ status: 'ready' } as const),
            done: false,
          })),
        ]);
        return undefined;
      }}
      onEdit={({ name, due }) => {
        change({
          ...set,
          name,
          due: due === '' ? undefined : parseDueDate(due),
        });
        return undefined;
      }}
      onTurnIn={(turnedIn) => {
        change({ ...set, turnedInAt: turnedIn ? now : undefined });
      }}
      {...rest}
      set={set}
    />
  );
}
