import { useState, type ReactNode } from 'react';

import { Button } from '@/units/button';
import { ErrorNotice } from '@/units/error-notice';
import { SegmentedControl } from '@/units/segmented-control';
import { TextField } from '@/units/text-field';

import { newProblems, type NewProblem } from './sets';

/** What saving comes to: nothing when it took, or why it was refused. A form
 *  that was refused stays, with what was typed. */
export type Saved = undefined | string | Promise<string | undefined>;

/** A small form in the pane, in the place of what it changes: its fields,
 *  then what it does and Cancel. */
function Form({
  title,
  action,
  notReady,
  onSubmit,
  onCancel,
  children,
}: {
  title: string;
  action: string;
  /** Why it can't be sent yet. */
  notReady?: string;
  /** Sends it; the form goes once it took. */
  onSubmit: () => Saved;
  /** Puts the form away: cancelled, or saved. */
  onCancel: () => void;
  children: ReactNode;
}) {
  const [refused, setRefused] = useState<string>();
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    const why = await onSubmit();
    setBusy(false);
    if (why === undefined) onCancel();
    else setRefused(why);
  };
  return (
    <form
      aria-label={title}
      className="min-w-0 space-y-4 rounded-(--ds-radius-control) border border-(--ds-border) p-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (notReady === undefined && !busy) void submit();
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') onCancel();
      }}
    >
      <h2 className="ds-body font-medium text-(--ds-fg)">{title}</h2>
      {children}
      {refused !== undefined && (
        <ErrorNotice variant="line" error={{ what: refused }} />
      )}
      <div className="flex gap-2">
        <Button variant="primary" type="submit" notReady={notReady} busy={busy}>
          {action}
        </Button>
        <Button onPress={onCancel}>Cancel</Button>
      </div>
    </form>
  );
}

const AREA =
  'ds-body block w-full resize-y rounded-(--ds-radius-control) border border-(--ds-border) bg-(--ds-bg) px-3 py-2 text-(--ds-fg) placeholder:text-(--ds-fg-muted)';

/** Adds problems at the end: named by the textbook's own numbers, to be
 *  looked up, or one written out in full (work-d24). */
export function AddProblems({
  onAdd,
  onCancel,
}: {
  onAdd: (problems: readonly NewProblem[]) => Saved;
  onCancel: () => void;
}) {
  const [how, setHow] = useState('book');
  const [text, setText] = useState('');
  const made = newProblems(text, how === 'book');
  return (
    <Form
      title="Add problems"
      action="Add"
      notReady={made.length === 0 ? 'Type at least one problem' : undefined}
      onSubmit={() => onAdd(made)}
      onCancel={onCancel}
    >
      <SegmentedControl
        label="Where they are from"
        value={how}
        onChange={setHow}
        options={[
          { id: 'book', label: 'From the textbook' },
          { id: 'own', label: 'Written out' },
        ]}
      />
      <textarea
        aria-label="Problems"
        autoFocus
        rows={4}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
        }}
        placeholder={
          how === 'book'
            ? '3.1: 1, 4, 7 (do c)\n3.2: 12'
            : 'Type or paste the whole problem'
        }
        className={AREA}
      />
      <p className="ds-small text-(--ds-fg-muted)">
        {how === 'book'
          ? 'The section, then its problems. One section a line; PSet looks each one up.'
          : 'One problem at a time. It is worked as you wrote it.'}
      </p>
    </Form>
  );
}

/** What a problem is, as the student types it. */
export interface TypedProblem {
  text: string;
  find: boolean;
  /** The printed page it is on, when they say. */
  page?: string;
}

/** Changes what a problem is: another reference, the page it is on, or its
 *  text written out. PSet then finds it again (work-d27). */
export function EditProblem({
  value,
  onSave,
  onCancel,
}: {
  value: TypedProblem;
  onSave: (next: TypedProblem) => Saved;
  onCancel: () => void;
}) {
  const [how, setHow] = useState(value.find ? 'book' : 'own');
  const [text, setText] = useState(value.text);
  const [page, setPage] = useState(value.page ?? '');
  const find = how === 'book';
  const typed = page.trim();
  return (
    <Form
      title="Edit this problem"
      action="Save"
      notReady={
        text.trim() === ''
          ? 'Type the problem'
          : find && typed !== '' && !/^\d+$/.test(typed)
            ? 'The page is a number'
            : undefined
      }
      onSubmit={() =>
        onSave({
          text: text.trim(),
          find,
          page: find && typed !== '' ? typed : undefined,
        })
      }
      onCancel={onCancel}
    >
      <SegmentedControl
        label="Where it is from"
        value={how}
        onChange={setHow}
        options={[
          { id: 'book', label: 'From the textbook' },
          { id: 'own', label: 'Written out' },
        ]}
      />
      {find ? (
        <div className="flex gap-3">
          <div className="min-w-0 flex-1">
            <TextField
              label="Problem"
              value={text}
              onChange={setText}
              placeholder="3.1 #7"
              note={false}
              autoFocus
            />
          </div>
          <div className="w-40 shrink-0">
            <TextField
              label="Page, if you know it"
              value={page}
              onChange={setPage}
              note={false}
            />
          </div>
        </div>
      ) : (
        <textarea
          aria-label="Problem"
          autoFocus
          rows={5}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
          }}
          placeholder="Type or paste the whole problem"
          className={AREA}
        />
      )}
    </Form>
  );
}

/** The professor's instructions for a problem, one a line. */
export function EditNote({
  value,
  onSave,
  onCancel,
}: {
  value: string;
  onSave: (lines: readonly string[]) => Saved;
  onCancel: () => void;
}) {
  const [text, setText] = useState(value);
  return (
    <Form
      title="Note from your professor"
      action="Save"
      onSubmit={() =>
        onSave(
          text
            .split('\n')
            .map((l) => l.trim())
            .filter((l) => l !== ''),
        )
      }
      onCancel={onCancel}
    >
      <textarea
        aria-label="Note, one instruction a line"
        autoFocus
        rows={3}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
        }}
        placeholder={'Do part c only\nNo PSpice'}
        className={AREA}
      />
    </Form>
  );
}

/** An assignment's name and due date. */
export function EditSet({
  name,
  due,
  onSave,
  onCancel,
}: {
  name: string;
  /** "2026-10-15", or empty. */
  due: string;
  onSave: (next: { name: string; due: string }) => Saved;
  onCancel: () => void;
}) {
  const [title, setTitle] = useState(name);
  const [date, setDate] = useState(due);
  return (
    <Form
      title="Edit this assignment"
      action="Save"
      notReady={title.trim() === '' ? 'It needs a name' : undefined}
      onSubmit={() => onSave({ name: title.trim(), due: date })}
      onCancel={onCancel}
    >
      <TextField
        label="Name"
        value={title}
        onChange={setTitle}
        note={false}
        autoFocus
      />
      <label className="ds-small block text-(--ds-fg-muted)">
        Due date
        <input
          type="date"
          value={date}
          onChange={(e) => {
            setDate(e.target.value);
          }}
          className="ds-body mt-1 block h-(--ds-control) rounded-(--ds-radius-control) border border-(--ds-border) bg-(--ds-bg) px-3 text-(--ds-fg) [color-scheme:dark]"
        />
      </label>
    </Form>
  );
}
