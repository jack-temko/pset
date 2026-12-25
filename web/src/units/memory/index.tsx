import { useRef, useState, type ReactNode } from 'react';

import { Button } from '@/units/button';
import { Link } from '@/units/link';
import { List, LIST_CAP } from '@/units/list';
import { ListRow } from '@/units/list-row';
import { MoreMenu } from '@/units/menu';
import { SectionHeading } from '@/units/section-heading';
import { TextField } from '@/units/text-field';
import { SAMPLE_ACTIONS, type MemoryActions } from './actions';
import { when, type Memory } from './sample';

export type { MemoryActions } from './actions';

export type { Memory } from './sample';

const ROW_MENU = [
  { id: 'edit', label: 'Edit' },
  { id: 'forget', label: 'Forget', danger: true },
] as const;

function Intro({ count, action }: { count: number; action?: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <SectionHeading count={count > 0 ? count : undefined} action={action}>
        Memory
      </SectionHeading>
      <p className="ds-small text-(--ds-fg-muted)">
        How you like things explained. PSet follows these in every answer.
      </p>
    </div>
  );
}

function AddField({
  onAdd,
  note,
}: {
  onAdd: (text: string) => Promise<boolean>;
  note?: ReactNode;
}) {
  const [text, setText] = useState('');
  const [round, setRound] = useState(0);
  const adding = useRef(false);
  const add = (v: string) => {
    const typed = v.trim();
    if (typed === '') return;
    // Pressing Add also takes the cursor from the field, which adds too: the
    // second of the two does nothing.
    if (adding.current) return;
    adding.current = true;
    void onAdd(typed).then((took) => {
      adding.current = false;
      if (!took) return;
      setText('');
      setRound((n) => n + 1);
    });
  };
  return (
    <TextField
      key={round}
      label="Add a memory"
      placeholder="Use V_0, V_1 for nodal voltages"
      multiline
      value={text}
      onChange={setText}
      onCommit={add}
      note={note ?? false}
      action={
        <Button
          onPress={() => {
            add(text);
          }}
        >
          Add
        </Button>
      }
    />
  );
}

function source(m: Memory, label: boolean): ReactNode[] {
  const date = when(m.at);
  if (m.source === 'you') return label ? ['You', date] : [date];
  // The chat it came from can be cleared: then there is nothing to open.
  if (m.chat === undefined) return ['Saved from Ask', date];
  return [
    <Link key="s" href={m.chat} tone="muted" size="small">
      {label ? 'Saved from Ask' : 'Open the chat'}
    </Link>,
    date,
  ];
}

function EditingRow({
  m,
  actions,
  onClose,
}: {
  m: Memory;
  actions: MemoryActions;
  onClose: () => void;
}) {
  const [draft, setDraft] = useState(m.text);
  const save = (v: string) => {
    const typed = v.trim();
    if (typed === '' || typed === m.text) onClose();
    else
      void actions.save(m.id, typed).then((took) => {
        if (took) onClose();
      });
  };
  return (
    <ListRow
      title={m.text}
      wrap
      titleField={
        <TextField
          label="Edit memory"
          inline="row"
          multiline
          autoFocus
          value={draft}
          onChange={setDraft}
          onCommit={save}
          onCancel={onClose}
        />
      }
      meta={source(m, true)}
      asideWidth="auto"
      aside={
        <div className="flex gap-2">
          <Button
            variant="primary"
            onPress={() => {
              save(draft);
            }}
          >
            Save
          </Button>
          <Button variant="quiet" onPress={onClose}>
            Cancel
          </Button>
        </div>
      }
    />
  );
}

/** One memory: its whole text, where it is from, and its menu. One Ask just
 *  saved has Keep and Edit in view. */
export function MemoryRow({
  memory: m,
  actions,
  course,
  startEditing = false,
}: {
  memory: Memory;
  actions: MemoryActions;
  /** Its course, on a page that spans them. */
  course?: string;
  startEditing?: boolean;
}) {
  const [editing, setEditing] = useState(startEditing);
  const close = () => {
    setEditing(false);
  };
  if (editing) return <EditingRow m={m} actions={actions} onClose={close} />;
  const edit = () => {
    setEditing(true);
  };
  const menu = (
    <MoreMenu
      label={`More for “${m.text}”`}
      items={ROW_MENU}
      onSelect={(id) => {
        if (id === 'edit') edit();
        else actions.forget(m.id);
      }}
    />
  );
  return (
    <ListRow
      title={m.text}
      wrap
      meta={[...(course === undefined ? [] : [course]), ...source(m, false)]}
      asideWidth="auto"
      aside={
        m.fresh === true ? (
          <div className="flex gap-2">
            <Button
              variant="quiet"
              onPress={() => {
                actions.keep(m.id);
              }}
            >
              Keep
            </Button>
            <Button variant="quiet" onPress={edit}>
              Edit
            </Button>
            {menu}
          </div>
        ) : (
          menu
        )
      }
    />
  );
}

/** The list's two sides, as a switch in its header (L11 of
 *  ideas/list-pattern-grill.md): the student's own and what Ask saved. */
const SIDES = [
  { id: 'new', label: 'New' },
  { id: 'you', label: 'Yours' },
  { id: 'ask', label: 'From Ask' },
] as const;

/** The memory area (memory-d1, memory-d6): the add field, then one list with
 *  New, Yours and From Ask as its header switch, five rows and "Show all N" to
 *  the list page (the list pattern). New, what Ask just saved, with Keep and
 *  Edit, shows only while it holds something, and the list opens on it. */
export function MemoryArea({
  memories,
  actions = SAMPLE_ACTIONS,
  editing,
  side: startSide,
  showAllHref,
  titled = true,
}: {
  /** Newest first. */
  memories: readonly Memory[];
  actions?: MemoryActions;
  /** The id of the memory that starts being edited. */
  editing?: string;
  /** Which side of the switch starts chosen; New when Ask saved something and none is given. */
  side?: 'new' | 'you' | 'ask';
  /** Where "Show all" goes: the list page's memories. */
  showAllHref: string;
  /** With its heading; without it where a fold already names it. */
  titled?: boolean;
}) {
  const waiting = memories.some((m) => m.fresh === true);
  const [picked, setPicked] = useState<string>(
    startSide ?? (waiting ? 'new' : 'you'),
  );
  if (memories.length === 0)
    return (
      <div className="flex min-w-0 flex-col gap-4">
        {titled && <Intro count={0} />}
        <p className="ds-body text-(--ds-fg)">
          PSet remembers how you like things explained, such as “use V_0, V_1
          for nodal voltages” or “no PSpice”. Add one below, or ask Ask to
          remember something.
        </p>
        <AddField onAdd={actions.add} />
      </div>
    );
  const sideOf = (m: Memory) => (m.fresh === true ? 'new' : m.source);
  const states = SIDES.map((s) => ({
    id: s.id,
    label: s.label,
    count: memories.filter((m) => sideOf(m) === s.id).length,
  })).filter((s) => s.id !== 'new' || s.count > 0);
  // New goes once its last memory is kept; the list falls back to Yours.
  const side = states.some((s) => s.id === picked) ? picked : 'you';
  return (
    <div className="flex min-w-0 flex-col gap-4">
      {titled && <Intro count={memories.length} />}
      <AddField onAdd={actions.add} />
      <List
        states={states}
        state={side}
        onState={setPicked}
        cap={LIST_CAP}
        showAllHref={showAllHref}
        empty={
          side === 'you'
            ? 'You have not added any yet'
            : 'Ask has not saved any yet'
        }
      >
        {memories
          .filter((m) => sideOf(m) === side)
          .map((m) => (
            <MemoryRow
              key={m.id}
              memory={m}
              actions={actions}
              startEditing={m.id === editing}
            />
          ))}
      </List>
    </div>
  );
}
