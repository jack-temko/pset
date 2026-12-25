import { useState } from 'react';

import { plural } from '@/lib/format';
import { Button } from '@/units/button';
import { ListRow } from '@/units/list-row';
import { dueText } from '@/units/set-line/dates';

import type { CourseActions } from './actions';
import type { CourseRead, ReadLine } from './sample';

/** An assignment sheet on its way in, at the top of Assignments: being read,
 *  failed, or read and waiting for the student. Nothing is added before they
 *  say so (student-decides): every line can be left out, and what is not a
 *  problem to hand in starts left out. */
export function ReadRow({
  read,
  today,
  actions,
}: {
  read: CourseRead;
  today: Date;
  actions: CourseActions;
}) {
  const { groups, failed } = read;
  const [left, setLeft] = useState<ReadonlySet<string>>(
    () =>
      new Set(
        (groups ?? []).flatMap((g) =>
          g.lines.filter((l) => l.skip === true).map((l) => l.id),
        ),
      ),
  );
  if (groups === undefined) {
    return (
      <ListRow
        title={read.source}
        meta={[
          read.waits === true ? (
            'Waiting'
          ) : failed === undefined ? (
            <span key="reading" className="ds-shimmer">
              {read.reading ?? 'Reading'}
            </span>
          ) : (
            <span key="failed" className="text-(--ds-danger)">
              {failed.what}
            </span>
          ),
        ]}
        aside={
          failed && (
            <div className="flex justify-end gap-2">
              {failed.incident !== undefined && (
                <Button
                  onPress={() => {
                    actions.tryAgain(failed.incident ?? '');
                  }}
                >
                  Try again
                </Button>
              )}
              <Button
                variant="quiet"
                onPress={() => {
                  actions.dismissRead(read.id);
                }}
              >
                Dismiss
              </Button>
            </div>
          )
        }
        asideWidth="auto"
      />
    );
  }
  const kept: ReadLine[] = groups
    .flatMap((g) => g.lines)
    .filter((l) => !left.has(l.id));
  const problems = kept.reduce((n, l) => n + l.problems, 0);
  return (
    <div className="space-y-4 px-4 py-4">
      <div className="flex min-w-0 items-start justify-between gap-4">
        <div className="min-w-0">
          <p className="ds-body font-medium text-(--ds-fg) [overflow-wrap:anywhere]">
            {`Add what’s on ${read.source}?`}
          </p>
          <p className="ds-small text-(--ds-fg-muted)">
            Untick anything you don’t have to do.
          </p>
        </div>
        <div className="flex shrink-0 gap-2">
          <Button
            variant="primary"
            notReady={
              kept.length === 0 ? 'Tick at least one line to add' : undefined
            }
            onPress={() => {
              actions.importRead(read.id, kept);
            }}
          >
            {`Add ${plural(problems, 'problem', 'problems')}`}
          </Button>
          <Button
            onPress={() => {
              actions.dismissRead(read.id);
            }}
          >
            Dismiss
          </Button>
        </div>
      </div>
      {groups.length === 0 && (
        <p className="ds-body text-(--ds-fg-muted)">
          PSet found nothing to hand in on it.
        </p>
      )}
      {groups.map((g) => (
        <fieldset key={g.id} className="min-w-0">
          <legend className="ds-body mb-1 text-(--ds-fg)">
            {g.title}
            <span className="text-(--ds-fg-muted)">
              {g.due ? ` · ${dueText(g.due, today).text}` : ' · No due date'}
              {g.updates === true ? ' · adds to the one you have' : ''}
            </span>
          </legend>
          {g.lines.map((l) => (
            <label
              key={l.id}
              className="ds-body flex min-w-0 cursor-pointer items-start gap-3 rounded-(--ds-radius-control) px-2 py-1 hover:bg-(--ds-hover)"
            >
              <input
                type="checkbox"
                checked={!left.has(l.id)}
                onChange={() => {
                  setLeft((was) => {
                    const next = new Set(was);
                    if (!next.delete(l.id)) next.add(l.id);
                    return next;
                  });
                }}
                className="mt-[5px] size-[14px] shrink-0 accent-(--ds-accent-solid)"
              />
              <span
                className={`min-w-0 [overflow-wrap:anywhere] ${left.has(l.id) ? 'text-(--ds-fg-muted)' : 'text-(--ds-fg)'}`}
              >
                {l.text}
                {l.note !== undefined && (
                  <span className="ds-small text-(--ds-fg-muted)">
                    {` · ${l.note}`}
                  </span>
                )}
              </span>
            </label>
          ))}
        </fieldset>
      ))}
    </div>
  );
}
