import { useEffect, useRef, useState } from 'react';

import { useCommands } from '@/lib/commands';
import { KEYS } from '@/lib/shortcuts';
import { MoreMenu, type MenuItem } from '@/units/menu';
import { Button } from '@/units/button';
import { Problem, type Fix, type ProblemCan } from '@/units/problem';
import {
  HELP_KINDS,
  type ProblemData,
  type ProblemMenuItem,
} from '@/units/problem/types';
import { ProblemStrip, type Chip } from '@/units/problem-strip';
import { DueStatus } from '@/units/set-line';
import { dueBadge } from '@/units/set-line/badge';
import { timeLeft } from '@/units/set-line/dates';
import { Summary } from '@/units/summary';
import { Tag } from '@/units/tag';
import { sessionMemory, summaryKey, type Memory } from './memory';
import { dayKey } from '@/units/heatmap/day';
import {
  AddProblems,
  EditNote,
  EditProblem,
  EditSet,
  type Saved,
  type TypedProblem,
} from './forms';
import {
  doneCount,
  nextToDo,
  type NewProblem,
  type SetMenuItem,
  type WorkSet,
} from './sets';

/** The least height of the pane, so a short thing that stands alone has room
 *  to be centred in. The workspace gives the real pane its own height. */
const PANE_MIN = 560;

export interface WorkProps {
  set: WorkSet;
  /** Where to start: a problem's id. Without it the pane goes to where the
   *  student left (S8), else the first problem still to do. */
  startAt?: string;
  /** Start on the summary. Without it a finished or turned-in set opens
   *  on the summary and an unfinished one on the remembered problem. */
  startSummary?: boolean;
  /** Where the place is kept. */
  memory?: Memory;
  /** The day "Due soon" counts from (the design page and tests). */
  today?: Date;
  /** What the screen can do for a problem; without it, everything. */
  can?: ProblemCan;
  /** The page link: turn the material to this page and outline the problem's
   *  box (P11). */
  onOpenPage?: (page: number, problemId: string) => void;
  /** Ask about this: open Ask with the problem as its chip (P6). Without it
   *  there is no such button. */
  onAsk?: (problemId: string) => void;
  onBackToCourse?: () => void;
  /** A problem marked done, or not. */
  onMark?: (problemId: string, done: boolean) => void;
  onRemove?: (problemId: string) => void;
  /** One place earlier (-1) or later (1). */
  onMove?: (problemId: string, by: -1 | 1) => void;
  /** What it is, typed again; without it the menu has no such item. */
  onEditProblem?: (problemId: string, next: TypedProblem) => Saved;
  /** The professor's note, one instruction a line. */
  onNote?: (problemId: string, lines: readonly string[]) => Saved;
  /** The rest of a problem's menu. */
  onProblemMenu?: (item: ProblemMenuItem, problemId: string) => void;
  onFix?: (fix: Fix, problemId: string) => void;
  onAdd?: (problems: readonly NewProblem[]) => Saved;
  /** Its name and its due date ("2026-10-15", or empty). */
  onEdit?: (next: { name: string; due: string }) => Saved;
  onTurnIn?: (turnedIn: boolean) => void;
  onDelete?: () => void;
  onPrint?: () => void;
  /** Box a problem on the page: the one named, or a new one. Without it the
   *  menus have no such item. */
  onBox?: (problemId: string | undefined) => void;
  /** The problem on screen changed; none on the summary. */
  onProblem?: (problemId: string | undefined) => void;
}

type Open = 'add' | 'edit' | 'note' | 'text' | 'paste';

/** The pane for one problem set: the set line, a strip of every problem,
 *  the one you are on, and at the end a finish card (P1, P5, P12). It draws
 *  the set it is given and says what the student did; only where they are
 *  in it is its own. */
export function Loaded({
  set,
  startAt,
  startSummary,
  memory = sessionMemory,
  today,
  can,
  onOpenPage,
  onAsk,
  onBackToCourse,
  onMark,
  onRemove,
  onMove,
  onEditProblem,
  onNote,
  onProblemMenu,
  onFix,
  onAdd,
  onEdit,
  onTurnIn,
  onDelete,
  onPrint,
  onBox,
  onProblem,
}: WorkProps) {
  const { problems, turnedInAt } = set;
  const [current, setCurrent] = useState(() => {
    const wanted = startAt ?? memory.get(set.id);
    const there = problems.find((p) => p.id === wanted);
    return (
      there?.id ?? problems.find((p) => !p.done)?.id ?? problems.at(0)?.id ?? ''
    );
  });
  const [seen, setSeen] = useState<ReadonlySet<string>>(
    () => new Set(current ? [current] : []),
  );
  const [wantsSummary, setSummary] = useState(() => {
    if (startSummary !== undefined) return startSummary;
    if (startAt !== undefined) return false;
    const kept = memory.get(summaryKey(set.id));
    if (kept !== undefined) return kept === '1';
    return (
      turnedInAt !== undefined ||
      (problems.length > 0 && problems.every((p) => p.done))
    );
  });
  const summary = wantsSummary && problems.length > 0;
  useEffect(() => {
    memory.set(summaryKey(set.id), summary ? '1' : '0');
  }, [memory, set.id, summary]);
  const turnedIn = turnedInAt !== undefined;
  const [asking, setAsking] = useState(false);
  const [open, setOpen] = useState<Open>();
  const close = () => {
    setOpen(undefined);
  };

  // The problem on screen can go (removed here, or in another tab): the one
  // that took its place is shown. `at` is where it was.
  const [at, setAt] = useState(() =>
    Math.max(
      0,
      problems.findIndex((p) => p.id === current),
    ),
  );
  const found = problems.findIndex((p) => p.id === current);
  const index = found >= 0 ? found : Math.min(at, problems.length - 1);
  if (found >= 0 && found !== at) setAt(found);
  const here = problems.at(index);
  const hereId = here?.id;
  useEffect(() => {
    if (hereId !== undefined) memory.set(set.id, hereId);
  }, [memory, set.id, hereId]);
  const tell = useRef(onProblem);
  useEffect(() => {
    tell.current = onProblem;
  });
  useEffect(() => {
    tell.current?.(summary ? undefined : hereId);
  }, [summary, hereId]);

  const go = (id: string) => {
    setCurrent(id);
    setSeen((s) => new Set(s).add(id));
    setSummary(false);
    close();
  };

  const chipOf = (p: ProblemData): Chip => {
    const base = { id: p.id, label: p.label, title: p.title };
    if (p.done) return { ...base, state: 'done', word: 'Done' };
    if (p.found.status === 'failed')
      return { ...base, state: 'failed', word: 'Not found' };
    if (p.found.status === 'finding')
      return { ...base, state: 'working', word: 'Finding the problem' };
    if (p.found.status === 'queued')
      return { ...base, state: 'queued', word: 'Queued' };
    if (p.found.status === 'waits')
      return { ...base, state: 'queued', word: 'Waiting' };
    const { help } = p;
    if (help && HELP_KINDS.some((k) => help[k].status === 'writing'))
      return { ...base, state: 'working', word: 'Writing the guide' };
    if (p.started || seen.has(p.id))
      return { ...base, state: 'started', word: 'Started' };
    return { ...base, state: 'todo', word: 'Not started' };
  };

  const done = doneCount(problems);
  const all = problems.length > 0 && done === problems.length;
  const after = here ? nextToDo(problems, here.id) : undefined;

  const mark = (id: string, value: boolean) => {
    onMark?.(id, value);
    // The last one done goes to the summary (work-d11).
    setSummary(value && problems.every((p) => p.done || p.id === id));
  };

  const next = () => {
    if (after !== undefined) go(after);
    else setSummary(true);
  };

  const turnIn = () => {
    setAsking(false);
    onTurnIn?.(true);
  };
  const wantTurnIn = () => {
    if (done < problems.length) setAsking(true);
    else turnIn();
  };
  const takeBack = () => {
    setAsking(false);
    onTurnIn?.(false);
  };

  const menu: readonly MenuItem<SetMenuItem>[] = [
    { id: 'add', label: 'Add problems' },
    ...(onBox
      ? [{ id: 'box' as const, label: 'Add one by boxing it on the page' }]
      : []),
    { id: 'edit', label: 'Edit' },
    { id: 'print', label: 'Print worksheet' },
    turnedIn
      ? { id: 'take-back', label: 'Take back' }
      : { id: 'turn-in', label: 'Turn in' },
    { id: 'delete', label: 'Remove', danger: true },
  ];

  const onSetItem = (item: SetMenuItem) => {
    switch (item) {
      case 'add':
      case 'edit':
        setOpen(item);
        break;
      case 'box':
        onBox?.(undefined);
        break;
      case 'print':
        onPrint?.();
        break;
      case 'turn-in':
        wantTurnIn();
        break;
      case 'take-back':
        takeBack();
        break;
      case 'delete':
        onDelete?.();
        break;
    }
  };

  const near = (by: -1 | 1) => problems.at(Math.max(0, index + by));
  const K = KEYS.work;
  useCommands([
    ...(here
      ? [
          {
            id: 'question.done',
            name: here.done ? 'Mark not done' : 'Mark done',
            key: K['question.done'],
            run: () => {
              if (here.found.status === 'ready') mark(here.id, !here.done);
            },
          },
          {
            id: 'problem.next',
            name: 'Next problem',
            key: K['problem.next'],
            run: () => {
              const to = near(1);
              if (summary) return;
              if (index < problems.length - 1 && to) go(to.id);
              else setSummary(true);
            },
          },
          {
            id: 'problem.previous',
            name: 'Previous problem',
            key: K['problem.previous'],
            run: () => {
              // From the summary, back is the problem it came after.
              const to = summary ? here : near(-1);
              if (to) go(to.id);
            },
          },
        ]
      : []),
    ...(here && !summary
      ? [
          ...(here.page !== undefined && onOpenPage
            ? [
                {
                  id: 'problem.page',
                  name: 'Show it on its page',
                  key: K['problem.page'],
                  run: () => {
                    if (here.page !== undefined) onOpenPage(here.page, here.id);
                  },
                },
              ]
            : []),
          {
            id: 'question.notes',
            name: 'Edit the note',
            key: K['question.notes'],
            run: () => {
              setOpen('note');
            },
          },
          ...(onEditProblem
            ? [
                {
                  id: 'question.edit',
                  name: 'Edit the problem',
                  key: K['question.edit'],
                  run: () => {
                    setOpen('text');
                  },
                },
              ]
            : []),
          ...(onBox
            ? [
                {
                  id: 'question.point_out',
                  name: 'Box this problem on the page',
                  key: K['question.point_out'],
                  run: () => {
                    onBox(here.id);
                  },
                },
              ]
            : []),
          {
            id: 'question.move.up',
            name: 'Move the problem earlier',
            key: K['question.move.up'],
            run: () => onMove?.(here.id, -1),
          },
          {
            id: 'question.move.down',
            name: 'Move the problem later',
            key: K['question.move.down'],
            run: () => onMove?.(here.id, 1),
          },
          {
            id: 'question.remove',
            name: 'Remove the problem',
            key: K['question.remove'],
            run: () => onRemove?.(here.id),
          },
        ]
      : []),
    ...(problems.length > 0
      ? [
          {
            id: 'summary',
            name: 'Summary',
            key: K.summary,
            run: () => {
              setSummary(true);
            },
          },
        ]
      : []),
    {
      id: 'question.add',
      name: 'Add problems',
      key: K['question.add'],
      run: () => {
        setOpen('add');
      },
    },
    ...(onBox
      ? [
          {
            id: 'question.box',
            name: 'Add a problem by boxing it on the page',
            key: K['question.box'],
            run: () => {
              onBox(undefined);
            },
          },
        ]
      : []),
    {
      id: 'set.edit',
      name: 'Edit the assignment’s name and due date',
      key: K['set.edit'],
      run: () => {
        setOpen('edit');
      },
    },
    {
      id: 'set.print',
      name: 'Print worksheet',
      key: K['set.print'],
      run: () => onPrint?.(),
    },
    {
      id: 'set.turn_in',
      name: turnedIn ? 'Take back the assignment' : 'Turn in',
      key: K['set.turn_in'],
      run: turnedIn ? takeBack : wantTurnIn,
    },
    {
      id: 'set.remove',
      name: 'Remove the assignment',
      key: K['set.remove'],
      run: () => onDelete?.(),
    },
    ...problems.map((p, i) => ({
      id: `problem:${p.id}`,
      name:
        p.label === `Problem ${String(i + 1)}`
          ? p.label
          : `Problem ${String(i + 1)}, ${p.label}`,
      group: 'Problems',
      onSearch: true,
      run: () => {
        go(p.id);
      },
    })),
  ]);

  const adding = open === 'add' && (
    <AddProblems onAdd={(made) => onAdd?.(made)} onCancel={close} />
  );

  // A problem being found or not found keeps the loaded layout (problem-d9);
  // only the summary and an empty assignment stand alone, centred.
  const stands = problems.length === 0 || summary;
  const minutes =
    set.minutesLeft === undefined ? '' : timeLeft(set.minutesLeft);

  return (
    <div
      className="@container mx-auto flex min-w-0 max-w-[760px] flex-col gap-4 py-6"
      style={{ minHeight: PANE_MIN }}
    >
      {/* One plain line, always one line (work-d21): the due tag, the date,
          the time left and the menu. The name is in the path and the tab. */}
      <div className="flex h-(--ds-row) min-w-0 items-center gap-3">
        <span className="shrink-0">
          {turnedIn ? (
            <Tag>Turned in</Tag>
          ) : all ? (
            <Tag>Done</Tag>
          ) : (
            dueBadge(set.due, today)
          )}
        </span>
        <span className="ds-small shrink-0 whitespace-nowrap text-(--ds-fg)">
          <DueStatus due={set.due} today={today} />
        </span>
        <span className="ds-small ds-tabular min-w-0 truncate text-(--ds-fg-muted)">
          {minutes}
        </span>
        <span className="ml-auto shrink-0">
          <MoreMenu
            variant="default"
            label="More for this assignment"
            items={menu}
            onSelect={onSetItem}
          />
        </span>
      </div>

      {turnedInAt && !summary && (
        <div className="ds-body flex min-w-0 flex-wrap items-center gap-3 rounded-(--ds-radius-control) border border-(--ds-border) px-4 py-2">
          <Tag>Turned in</Tag>
          <span className="min-w-0 flex-1 text-(--ds-fg-muted)">
            You can still look through it.
          </span>
          <Button onPress={takeBack}>Take back</Button>
        </div>
      )}

      {asking && (
        <div
          role="alert"
          className="ds-body flex min-w-0 flex-wrap items-center gap-3 rounded-(--ds-radius-control) border border-(--ds-attention) px-4 py-2"
        >
          <span className="min-w-0 flex-1 text-(--ds-fg)">
            {problems.length - done} of {problems.length} aren&apos;t done. Turn
            in anyway?
          </span>
          <Button variant="primary" onPress={turnIn}>
            Turn in anyway
          </Button>
          <Button
            onPress={() => {
              setAsking(false);
            }}
          >
            Keep working
          </Button>
        </div>
      )}

      {open === 'edit' && (
        <EditSet
          name={set.name}
          due={set.due ? dayKey(set.due) : ''}
          onSave={(n) => onEdit?.(n)}
          onCancel={close}
        />
      )}
      {problems.length > 0 && adding}

      {problems.length > 0 && (
        <ProblemStrip
          chips={problems.map(chipOf)}
          current={summary ? undefined : hereId}
          summary={summary}
          allDone={all}
          onJump={go}
          onSummary={() => {
            setSummary(true);
          }}
        />
      )}

      <div
        className={`flex min-w-0 flex-1 flex-col ${stands ? 'justify-center' : ''}`}
      >
        {problems.length === 0 && adding ? (
          adding
        ) : problems.length === 0 ? (
          <div className="mx-auto flex max-w-[520px] flex-col items-center gap-3 text-center">
            <h2 className="ds-heading text-(--ds-fg)">No problems yet</h2>
            <p className="ds-body text-(--ds-fg-muted)">
              Add the problems of this assignment to start working.
            </p>
            <Button
              variant="primary"
              onPress={() => {
                setOpen('add');
              }}
            >
              Add problems
            </Button>
          </div>
        ) : summary ? (
          <Summary
            problems={problems.map((p) => ({
              id: p.id,
              label: p.label,
              title: p.title,
              state: chipOf(p).state,
              minutes: p.minutes ?? 0,
            }))}
            due={set.due}
            finished={set.finishedAt}
            turnedIn={turnedInAt}
            onTurnIn={wantTurnIn}
            onTakeBack={takeBack}
            onBack={onBackToCourse}
            onContinue={go}
          />
        ) : (
          here && (
            <Problem
              key={here.id}
              problem={here}
              index={index + 1}
              can={can}
              editing={
                open === 'note' ? (
                  <EditNote
                    value={
                      here.noteText ??
                      (here.note ?? []).map((n) => n.t ?? '').join('')
                    }
                    onSave={(lines) => onNote?.(here.id, lines)}
                    onCancel={close}
                  />
                ) : open === 'text' || open === 'paste' ? (
                  <EditProblem
                    value={
                      open === 'paste'
                        ? { text: '', find: false }
                        : (here.typed ?? { text: here.label, find: true })
                    }
                    onSave={(next) => onEditProblem?.(here.id, next)}
                    onCancel={close}
                  />
                ) : undefined
              }
              onDone={(v) => {
                mark(here.id, v);
              }}
              onAsk={
                onAsk &&
                (() => {
                  onAsk(here.id);
                })
              }
              onOpenPage={() => {
                if (here.page !== undefined) onOpenPage?.(here.page, here.id);
              }}
              onNext={next}
              onMenu={(item) => {
                if (item === 'remove') onRemove?.(here.id);
                else if (item === 'notes') setOpen('note');
                else if (item === 'point-out') onBox?.(here.id);
                else if (item === 'edit' || item === 'wrong-problem')
                  setOpen('text');
                else if (item === 'move-up') onMove?.(here.id, -1);
                else if (item === 'move-down') onMove?.(here.id, 1);
                else onProblemMenu?.(item, here.id);
              }}
              onFix={(fix) => {
                if (fix === 'paste') setOpen('paste');
                else if (fix === 'box') onBox?.(here.id);
                else onFix?.(fix, here.id);
              }}
            />
          )
        )}
      </div>
    </div>
  );
}

/** The pane's quiet form: its column at the pane's height, empty. Every line
 *  in it (the due tag, the date, the strip, the problem) is the set's. */
export function Quiet() {
  return (
    <div
      className="@container mx-auto flex min-w-0 max-w-[760px] flex-col gap-4 py-6"
      style={{ minHeight: PANE_MIN }}
    />
  );
}
