import { useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';

import { ApiError, viewOf } from '@/api/client';
import type { Condition } from '@/api/gen/condition';
import { ACTIONS, type ActionId } from '@/api/gen/actions';
import { blockedBy, blockedText } from '@/data/actions';
import { useKey } from '@/data/keys';
import {
  allMaterials,
  allSets,
  conditionsList,
  coursesList,
  useList,
} from '@/data/resources';
import { pressUndo, sayRefused } from '@/data/undo';
import {
  CommandsContext,
  type Command,
  type CommandsSink,
} from '@/lib/commands';
import { KEYS } from '@/lib/shortcuts';
import { Palette } from '@/units/palette';
import type { PaletteItem } from '@/units/palette/search';

import { courseHref, HOME, materialHref, setHref, SETTINGS } from './hrefs';

const isAction = (id: string): id is ActionId => Object.hasOwn(ACTIONS, id);

/** Whether something is open over the page: its keys are its own then. */
const covered = () =>
  document.querySelector('[role="menu"], [role="dialog"]') !== null;

/** What the commands on screen look like, without what they do: the host is
 *  drawn again only when this changes, not each time a screen is. */
const look = (all: readonly Command[]) =>
  all
    .map((c) => [c.id, c.name, c.key ?? '', c.group ?? ''].join('\t'))
    .join('\n');

/**
 * The keys and the palette of a page (C1 to C3). Screens declare what they
 * can do with `useCommands`; this binds each one's key and lists them all
 * under Ctrl+K, with everything there is to go to by name.
 */
export function PaletteHost({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [held] = useState(() => new Map<symbol, readonly Command[]>());
  const [, redraw] = useState('');
  const sink = useMemo(
    (): CommandsSink => ({
      set: (owner, commands) => {
        if (commands.length === 0) held.delete(owner);
        else held.set(owner, commands);
        redraw(look([...held.values()].flat()));
      },
    }),
    [held],
  );
  const conditions = useList(conditionsList);
  const missing = (id: string): Condition | undefined =>
    conditions.state === 'ready' && isAction(id)
      ? blockedBy(id, conditions.items)
      : undefined;

  const everywhere: readonly Command[] = [
    {
      id: 'undo',
      name: 'Undo',
      key: KEYS.everywhere.undo,
      run: () => void pressUndo(),
    },
    {
      id: 'go.home',
      name: 'Home',
      group: 'Go to',
      key: KEYS.everywhere.home,
      run: () => void navigate(HOME),
    },
    {
      id: 'go.settings',
      name: 'Settings',
      group: 'Go to',
      key: KEYS.everywhere.settings,
      run: () => void navigate(SETTINGS),
    },
  ];
  // Newest first would jump as panes come and go: they are in the order the
  // screens declared them.
  const here = [...held.values()].flat();
  const commands = [...here, ...everywhere];
  /** The newest of that name: what is on screen now, not as last drawn. */
  const now = (id: string) =>
    [...held.values()].flat().find((c) => c.id === id) ??
    everywhere.find((c) => c.id === id);

  const run = (id: string) => {
    const stop = missing(id);
    if (stop !== undefined) {
      sayRefused(
        new ApiError(409, stop.error ?? viewOf('internal.unexpected')),
      );
      return;
    }
    now(id)?.run();
  };

  useKey(
    KEYS.everywhere.palette,
    () => {
      setOpen((o) => !o);
    },
    { whileTyping: true },
  );

  return (
    <CommandsContext.Provider value={sink}>
      {children}
      {commands.map(
        (c) =>
          // Ctrl+Z is bound with the live data, which every screen has.
          c.key !== undefined &&
          c.id !== 'undo' && (
            <Shortcut
              key={c.id}
              shortcut={c.key}
              run={() => {
                run(c.id);
              }}
            />
          ),
      )}
      {open && (
        <OpenPalette
          commands={commands.map((c) => {
            const stop = missing(c.id);
            return {
              id: c.id,
              label: c.name,
              group: c.group ?? 'Actions',
              shortcut: c.key,
              onSearch: c.onSearch,
              blocked: stop && blockedText(stop),
            };
          })}
          onClose={() => {
            setOpen(false);
          }}
          onPick={(id) => {
            setOpen(false);
            // Once the palette is gone: what it opens takes the cursor, and
            // the palette giving it back must not take it away again.
            setTimeout(() => {
              if (missing(id) !== undefined) void navigate(SETTINGS);
              else now(id)?.run();
            }, 0);
          }}
          onGo={(to) => {
            setOpen(false);
            void navigate(to);
          }}
        />
      )}
    </CommandsContext.Provider>
  );
}

function Shortcut({ shortcut, run }: { shortcut: string; run: () => void }) {
  useKey(shortcut, () => {
    if (!covered()) run();
  });
  return null;
}

/** The palette with its names, read as it opens. What the store holds
 *  already is there at once; the rest comes in as it lands. */
function OpenPalette({
  commands,
  onPick,
  onGo,
  onClose,
}: {
  commands: readonly PaletteItem[];
  onPick: (id: string) => void;
  onGo: (to: string) => void;
  onClose: () => void;
}) {
  const courses = useList(coursesList);
  const sets = useList(allSets);
  const materials = useList(allMaterials);
  const { places, to } = useMemo(() => {
    const cs = courses.state === 'ready' ? courses.items : [];
    const nameOf = (id: string) => cs.find((c) => c.id === id)?.name;
    const rows: PaletteItem[] = [];
    const hrefs = new Map<string, string>();
    const add = (row: PaletteItem, href: string) => {
      rows.push(row);
      hrefs.set(row.id, href);
    };
    for (const c of cs) {
      add(
        { id: `course:${c.id}`, label: c.name, group: 'Courses' },
        courseHref(c.id),
      );
    }
    for (const s of sets.state === 'ready' ? sets.items : []) {
      add(
        {
          id: `set:${s.id}`,
          label: s.title,
          note: nameOf(s.courseId),
          group: 'Assignments',
          onSearch: true,
        },
        setHref(s.courseId, s.id),
      );
    }
    for (const x of materials.state === 'ready' ? materials.items : []) {
      add(
        {
          id: `material:${x.id}`,
          label: x.title,
          note: nameOf(x.courseId),
          group: 'Materials',
          onSearch: true,
        },
        materialHref(x.courseId, x.id),
      );
    }
    return { places: rows, to: hrefs };
  }, [courses, sets, materials]);
  return (
    <Palette
      items={[...commands, ...places]}
      onClose={onClose}
      onPick={(id) => {
        const href = to.get(id);
        if (href === undefined) onPick(id);
        else onGo(href);
      }}
    />
  );
}
