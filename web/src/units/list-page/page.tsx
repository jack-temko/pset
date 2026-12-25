import { ChevronDown } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/units/button';
import { Arrives } from '@/design/arrives';
import type { Waits } from '@/design/loading';
import { List } from '@/units/list';
import { ListRow } from '@/units/list-row';
import { Menu, MoreMenu } from '@/units/menu';
import { TextField } from '@/units/text-field';
import { TopBar } from '@/units/top-bar';
import { CourseRow } from '@/units/course-row';
import { SAMPLE_ACTIONS, type CourseActions } from '@/units/course/actions';
import { MaterialRow, SetRow } from '@/units/course/rows';
import { ErrorNotice, type ErrorWords } from '@/units/error-notice';
import type {
  PageCourse,
  PageData,
  PageMaterial,
  PageMemory,
  PageSet,
} from './sample';

/** The "..." menu's slot at a row's end, as on Course: its 32px button and the gap. */
const MENU_SLOT = 44;

const DAY = new Intl.DateTimeFormat('en-US', {
  month: 'short',
  day: 'numeric',
});

export interface Filters {
  /** Matches names. */
  query: string;
  /** A course's id (its name in the sample), or 'all'. */
  course: string;
  /** The list's state: 'todo' or 'done' for work, 'yours' or 'ask' for memories. */
  state: string;
  /** A sort id; without one the state's own default (list-page-d5). */
  sort?: string;
}

interface Option {
  id: string;
  label: string;
}

const SORTS: Record<PageData['kind'], readonly Option[]> = {
  work: [
    { id: 'due', label: 'Due date' },
    { id: 'recent', label: 'Newest finished' },
    { id: 'name', label: 'Name' },
  ],
  memories: [
    { id: 'newest', label: 'Newest first' },
    { id: 'oldest', label: 'Oldest first' },
  ],
  courses: [
    { id: 'name', label: 'Name' },
    { id: 'todo', label: 'Most to do' },
  ],
  materials: [
    { id: 'name', label: 'Name' },
    { id: 'pages', label: 'Longest first' },
  ],
};

const STATES: Record<PageData['kind'], readonly Option[]> = {
  work: [
    { id: 'todo', label: 'To do' },
    { id: 'done', label: 'Done' },
  ],
  memories: [
    { id: 'yours', label: 'Yours' },
    { id: 'ask', label: 'From Ask' },
  ],
  courses: [],
  materials: [
    { id: 'textbooks', label: 'Textbooks' },
    { id: 'materials', label: 'Materials' },
  ],
};

const WORDS = {
  work: {
    title: 'Assignments',
    search: 'Search assignments',
    none: 'No assignments match',
  },
  memories: {
    title: 'Memories',
    search: 'Search memories',
    none: 'No memories match',
  },
  courses: {
    title: 'Courses',
    search: 'Search courses',
    none: 'No courses match',
  },
  materials: {
    title: 'Materials',
    search: 'Search materials',
    none: 'No materials match',
  },
};

/** Work by due date while to do and newest finished once done; memories
 *  newest first (A5 of the grill). */
function defaultSort(kind: PageData['kind'], state: string) {
  if (kind === 'memories') return 'newest';
  if (kind === 'courses' || kind === 'materials') return 'name';
  return state === 'done' ? 'recent' : 'due';
}

const stamp = (d: Date | undefined, none: number) => d?.getTime() ?? none;

/** When a set was finished; one nobody noted goes last. */
const finishedAt = (s: PageSet) =>
  s.finished instanceof Date ? s.finished.getTime() : 0;

function sortSets(items: readonly PageSet[], sort: string): PageSet[] {
  const by: Record<string, (a: PageSet, b: PageSet) => number> = {
    due: (a, b) => stamp(a.due, Infinity) - stamp(b.due, Infinity),
    recent: (a, b) => finishedAt(b) - finishedAt(a),
    name: (a, b) =>
      a.name.localeCompare(b.name, 'en', { numeric: true }) ||
      a.course.localeCompare(b.course),
  };
  return [...items].sort(by[sort] ?? by.due);
}

/** A menu that shows what it is set to: "Course  All courses". */
function Choice({
  label,
  value,
  options,
  onPick,
}: {
  label: string;
  value: string;
  options: readonly Option[];
  onPick: (id: string) => void;
}) {
  const [at, setAt] = useState<{ x: number; y: number }>();
  return (
    <>
      <button
        type="button"
        data-menu-trigger
        aria-haspopup="menu"
        aria-expanded={at !== undefined}
        onClick={(e) => {
          const r = e.currentTarget.getBoundingClientRect();
          setAt((a) => (a ? undefined : { x: r.left, y: r.bottom + 4 }));
        }}
        className="ds-body inline-flex h-(--ds-control) shrink-0 items-center gap-2 rounded-(--ds-radius-control) border border-(--ds-border) bg-transparent px-3 whitespace-nowrap hover:bg-(--ds-hover) active:bg-(--ds-pressed)"
      >
        <span className="text-(--ds-fg-muted)">{label}</span>
        <span className="font-medium text-(--ds-fg)">{value}</span>
        <ChevronDown
          size={14}
          aria-hidden
          className="shrink-0 text-(--ds-fg-muted)"
        />
      </button>
      {at && (
        <Menu
          at={at}
          label={label}
          groups={[{ items: options }]}
          onClose={() => {
            setAt(undefined);
          }}
          onPick={(id) => {
            setAt(undefined);
            onPick(id);
          }}
        />
      )}
    </>
  );
}

function MemoryRow({
  memory,
  spanning,
}: {
  memory: PageMemory;
  spanning: boolean;
}) {
  return (
    <ListRow
      title={memory.text}
      meta={[
        ...(spanning ? [memory.course] : []),
        `Added ${DAY.format(memory.added)}`,
      ]}
      aside={
        <div className="flex justify-end">
          <MoreMenu
            label={`More for ${memory.text}`}
            items={[
              { id: 'edit', label: 'Edit' },
              { id: 'forget', label: 'Forget', danger: true },
            ]}
          />
        </div>
      }
      asideWidth={MENU_SLOT}
    />
  );
}

/** What a finished set says at its right. */
const finishedText = (s: PageSet) =>
  s.finished instanceof Date ? `Finished ${DAY.format(s.finished)}` : undefined;

/** The one list page every list passes into (list-page-d1): a path back, a
 *  heading, a filter bar and the same list box with every match in one
 *  scroll. Filters start from where "Show all" came from and live in this
 *  component's state; the URL holds them once the page is wired
 *  (list-page-d3). */
export function Page({
  kind,
  page,
  initial,
  today,
  courseHref,
  actions = SAMPLE_ACTIONS,
  failed,
  onRetry,
  homeHref = '/',
  settingsHref = '/settings',
  loading,
}: Waits<
  {
    /** Which list: known from the "Show all" that opened it. */
    kind: PageData['kind'];
    /** Where the filters start: what "Show all" came from. */
    initial?: Partial<Filters>;
    /** The moment due dates count from. */
    today: Date;
    /** Where a course goes, by its id (its name in the sample). */
    courseHref: (course: string) => string;
    /** What a row's menu does. */
    actions?: CourseActions;
    /** Why the list could not be read. */
    failed?: ErrorWords;
    onRetry?: () => void;
    homeHref?: string;
    settingsHref?: string;
  },
  { page: PageData }
>) {
  const start: Filters = {
    query: '',
    course: 'all',
    state: STATES[kind].at(0)?.id ?? '',
    ...initial,
  };
  const [seen, setSeen] = useState(initial);
  const [f, setF] = useState(start);
  // The filters follow the "Show all" that opened the page, and stay as the
  // student set them while its rows change under them.
  if (seen !== initial) {
    setSeen(initial);
    setF(start);
  }

  const words = WORDS[kind];
  const items: readonly (PageSet | PageMemory | PageCourse | PageMaterial)[] =
    loading === true || failed !== undefined ? [] : page.items;
  const idOf = (i: (typeof items)[number]) =>
    'courseId' in i && i.courseId !== undefined ? i.courseId : i.course;
  const courses = new Map(items.map((i) => [idOf(i), i.course]));
  const needle = f.query.trim().toLowerCase();
  const narrowed = items.filter(
    (i) =>
      (f.course === 'all' || idOf(i) === f.course) &&
      ('text' in i ? i.text : i.name).toLowerCase().includes(needle),
  );
  const side = (id: string) =>
    narrowed.filter((i) =>
      'source' in i
        ? i.source === id
        : 'total' in i
          ? id === 'done'
            ? i.finished !== undefined
            : i.finished === undefined
          : 'pages' in i
            ? (id === 'textbooks') === (i.textbook === true)
            : true,
    );
  const states = STATES[kind].map((s) => ({
    id: s.id,
    label: s.label,
    count: side(s.id).length,
  }));
  const sort = f.sort ?? defaultSort(kind, f.state);
  const sorts = SORTS[kind];
  const matches = side(f.state);
  const spanning = f.course === 'all';
  const courseName = courses.get(f.course) ?? f.course;
  const set = (patch: Partial<Filters>) => {
    setF((v) => ({ ...v, ...patch }));
  };

  // A search that matches nothing says so and offers Clear filters; an empty
  // side with no search says its own quiet line, and the list stays on it (L8).
  const empty =
    needle !== '' ? (
      <>
        <span>{words.none}</span>
        <Button
          variant="quiet"
          onPress={() => {
            set({ query: '', course: 'all' });
          }}
        >
          Clear filters
        </Button>
      </>
    ) : kind === 'work' ? (
      f.state === 'done' ? (
        'Nothing done yet'
      ) : (
        'Nothing to do'
      )
    ) : (
      'Nothing here yet'
    );

  const header: { states: typeof states } | { states?: undefined } =
    kind === 'courses' ? {} : { states };
  const rows = () => {
    if (kind === 'work')
      return sortSets(matches as PageSet[], sort).map((s) => (
        <SetRow
          key={s.id}
          set={{
            ...s,
            finished: s.finished !== undefined,
            finishedText: finishedText(s),
          }}
          today={today}
          course={
            spanning ? { name: s.course, href: courseHref(idOf(s)) } : undefined
          }
          actions={actions}
        />
      ));
    if (kind === 'courses')
      return [...(matches as PageCourse[])]
        .sort((a, b) =>
          sort === 'todo'
            ? b.todo - a.todo || a.name.localeCompare(b.name)
            : a.name.localeCompare(b.name),
        )
        .map((c) => (
          <CourseRow
            key={c.id}
            name={c.name}
            href={c.href ?? courseHref(c.name)}
            todo={c.todo}
            materials={c.materials}
            weekMinutes={c.weekMinutes}
          />
        ));
    if (kind === 'materials')
      return [...(matches as PageMaterial[])]
        .sort((a, b) =>
          sort === 'pages'
            ? b.pages - a.pages
            : a.name.localeCompare(b.name, 'en', { numeric: true }),
        )
        .map((m) => (
          <MaterialRow
            key={m.id}
            material={m}
            course={
              spanning
                ? { name: m.course, href: courseHref(idOf(m)) }
                : undefined
            }
            actions={actions}
          />
        ));
    const memories = matches as PageMemory[];
    return (sort === 'oldest' ? [...memories].reverse() : memories).map((m) => (
      <MemoryRow key={m.id} memory={m} spanning={spanning} />
    ));
  };

  return (
    <div>
      <TopBar
        homeHref={homeHref}
        settingsHref={settingsHref}
        path={[
          ...(spanning
            ? []
            : [{ label: courseName, href: courseHref(f.course) }]),
          { label: words.title },
        ]}
      />
      <div className="px-(--ds-gutter) pb-16">
        <div className="@container mx-auto max-w-(--ds-page-width)">
          <div className="ds-room-display">
            <h1 className="ds-display text-(--ds-fg)">{words.title}</h1>
          </div>
          <div className="mb-4 flex min-w-0 items-center gap-3">
            <div className="min-w-0 flex-1">
              <TextField
                label="Search"
                labelHidden
                note={false}
                placeholder={words.search}
                value={f.query}
                onChange={(query) => {
                  set({ query });
                }}
              />
            </div>
            {kind !== 'courses' && (
              <Choice
                label="Course"
                value={spanning ? 'All courses' : courseName}
                options={[
                  { id: 'all', label: 'All courses' },
                  ...[...courses].map(([id, label]) => ({ id, label })),
                ]}
                onPick={(course) => {
                  set({ course });
                }}
              />
            )}
            <Choice
              label="Sort"
              value={sorts.find((s) => s.id === sort)?.label ?? ''}
              options={sorts}
              onPick={(next) => {
                set({ sort: next });
              }}
            />
          </div>
          <Arrives screen={`list-${kind}`} ready={loading !== true}>
            {failed && (
              <ErrorNotice
                error={failed}
                actions={[{ label: 'Try again', onPress: onRetry }]}
              />
            )}
            {loading !== true && failed === undefined && (
              <List
                {...header}
                state={f.state}
                onState={(state) => {
                  set({ state, sort: undefined });
                }}
                empty={empty}
              >
                {rows()}
              </List>
            )}
          </Arrives>
        </div>
      </div>
    </div>
  );
}
