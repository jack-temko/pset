import { useRef, useState, type ReactNode } from 'react';

import { plural } from '@/lib/format';
import { Link } from '@/units/link';
import { ListRow } from '@/units/list-row';
import { MoreMenu } from '@/units/menu';
import { ProgressBar } from '@/units/progress-bar';
import { DueStatus } from '@/units/set-line';
import { dueBadge } from '@/units/set-line/badge';
import { timeLeft } from '@/units/set-line/dates';
import { TextField } from '@/units/text-field';

import type { CourseActions } from './actions';
import type { CourseMaterial, CourseSet } from './sample';

/** The aside of an assignment's row: the progress bar, then its menu. */
const WORK_ASIDE = 'clamp(200px, 24cqw, 360px)';

/** Opens a row's address from its menu, as its title does. */
const open = (row: HTMLElement | null) => {
  row?.querySelector<HTMLAnchorElement>('a[data-row-link]')?.click();
};

/** The name being changed, in its place: Enter or leaving saves, Escape
 *  cancels, and an empty name changes nothing. The field stays, showing what
 *  was typed, until the new name is on screen. */
export function NameField({
  value,
  inline,
  onRename,
  onClose,
}: {
  value: string;
  inline: 'row' | 'heading';
  onRename: (name: string) => Promise<void>;
  onClose: () => void;
}) {
  const [name, setName] = useState(value);
  return (
    <TextField
      label="Name"
      value={name}
      onChange={setName}
      onCommit={(v) => {
        const next = v.trim();
        if (next === '' || next === value) onClose();
        else void onRename(next).then(onClose);
      }}
      onCancel={onClose}
      inline={inline}
      autoFocus
    />
  );
}

/** One assignment: its due tag, time left, due date and progress. A finished
 *  one says how many problems it had (a full bar would say nothing). */
export function SetRow({
  set,
  today,
  course,
  actions,
}: {
  set: CourseSet;
  today: Date;
  /** Its course, on a page that spans them. */
  course?: { name: string; href: string };
  actions: CourseActions;
}) {
  const row = useRef<HTMLDivElement>(null);
  const [renaming, setRenaming] = useState(false);
  const time = set.minutesLeft === undefined ? '' : timeLeft(set.minutesLeft);
  const finished = set.finished === true;
  const count =
    set.total === 0
      ? 'No problems yet'
      : plural(set.total, 'problem', 'problems');
  const meta: ReactNode[] = [
    ...(course
      ? [
          <Link
            key="course"
            href={course.href}
            tone="muted"
            size="small"
            className="[overflow-wrap:normal]"
          >
            {course.name}
          </Link>,
        ]
      : []),
    ...(time !== '' && !finished ? [time] : [count]),
  ];
  return (
    <div ref={row}>
      <ListRow
        title={set.name}
        titleField={
          renaming ? (
            <NameField
              value={set.name}
              inline="row"
              onRename={(n) => actions.renameSet(set.id, n)}
              onClose={() => {
                setRenaming(false);
              }}
            />
          ) : undefined
        }
        href={set.href ?? '#'}
        rowLink
        label={finished ? undefined : dueBadge(set.due, today)}
        status={
          finished ? (
            (set.finishedText ?? '')
          ) : (
            <DueStatus due={set.due} today={today} />
          )
        }
        meta={meta}
        aside={
          <div className="flex items-center gap-3">
            <div className="min-w-0 flex-1">
              {!finished && set.total > 0 && (
                <ProgressBar done={set.done} total={set.total} />
              )}
            </div>
            <MoreMenu
              label={`More for ${set.name}`}
              items={[
                { id: 'open', label: 'Open' },
                { id: 'rename', label: 'Rename' },
                { id: 'remove', label: 'Remove', danger: true },
              ]}
              onSelect={(id) => {
                if (id === 'open') open(row.current);
                if (id === 'rename') setRenaming(true);
                if (id === 'remove') actions.removeSet(set.id);
              }}
            />
          </div>
        }
        asideWidth={WORK_ASIDE}
      />
    </div>
  );
}

/** One material: how long it is, or how its reading in is going. */
export function MaterialRow({
  material,
  course,
  actions,
}: {
  material: CourseMaterial;
  course?: { name: string; href: string };
  actions: CourseActions;
}) {
  const row = useRef<HTMLDivElement>(null);
  const file = useRef<HTMLInputElement>(null);
  const [renaming, setRenaming] = useState(false);
  const { failed } = material;
  const state: ReactNode =
    material.waits === true ? (
      'Waiting to be read'
    ) : material.reading !== undefined ? (
      <span key="reading" className="ds-shimmer">
        {material.reading}
      </span>
    ) : failed !== undefined ? (
      <span key="failed" className="text-(--ds-danger)">
        {failed.what}
      </span>
    ) : (
      plural(material.pages, 'page', 'pages')
    );
  return (
    <div ref={row}>
      <input
        ref={file}
        type="file"
        accept=".pdf,application/pdf"
        hidden
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) actions.newVersion(material.id, f);
          e.target.value = '';
        }}
      />
      <ListRow
        title={material.name}
        titleField={
          renaming ? (
            <NameField
              value={material.name}
              inline="row"
              onRename={(n) => actions.renameMaterial(material.id, n)}
              onClose={() => {
                setRenaming(false);
              }}
            />
          ) : undefined
        }
        href={material.href ?? '#'}
        rowLink
        meta={[
          ...(course
            ? [
                <Link
                  key="course"
                  href={course.href}
                  tone="muted"
                  size="small"
                  className="[overflow-wrap:normal]"
                >
                  {course.name}
                </Link>,
              ]
            : []),
          state,
        ]}
        aside={
          <div className="flex justify-end">
            <MoreMenu
              label={`More for ${material.name}`}
              items={[
                { id: 'open', label: 'Open' },
                ...(failed?.incident === undefined
                  ? []
                  : [{ id: 'again' as const, label: 'Try again' }]),
                { id: 'rename', label: 'Rename' },
                {
                  id: 'move',
                  label: material.textbook
                    ? 'Move to Materials'
                    : 'Move to Textbooks',
                },
                { id: 'version', label: 'Upload a new version' },
                { id: 'remove', label: 'Remove', danger: true },
              ]}
              onSelect={(id) => {
                if (id === 'open') open(row.current);
                if (id === 'again' && failed?.incident !== undefined)
                  actions.tryAgain(failed.incident);
                if (id === 'rename') setRenaming(true);
                if (id === 'move')
                  actions.moveMaterial(material.id, !material.textbook);
                if (id === 'version') file.current?.click();
                if (id === 'remove') actions.removeMaterial(material.id);
              }}
            />
          </div>
        }
        asideWidth={32}
      />
    </div>
  );
}
