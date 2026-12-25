import { Plus } from 'lucide-react';
import { useRef, useState, type DragEvent } from 'react';

import { Arrives } from '@/design/arrives';
import { useCommands } from '@/lib/commands';
import { KEYS } from '@/lib/shortcuts';
import type { Waits } from '@/design/loading';
import { money, plural } from '@/lib/format';
import { Button } from '@/units/button';
import { BarChart } from '@/units/bar-chart';
import { Fold } from '@/units/fold';
import { Heatmap } from '@/units/heatmap';
import { studyDay } from '@/units/heatmap/day';
import { ChangeText, Moved } from '@/units/home/parts';
import { Beside, Caption, Row, Rows } from '@/units/home/layouts';
import { WEEKS } from '@/units/home/options';
import { changeOf, homeStats } from '@/units/home/stats';
import { List, LIST_CAP } from '@/units/list';
import { countBeside } from '@/units/list/count';
import { NewRow } from '@/units/list-row/new-row';
import { Menu, MoreMenu, MENU_WIDTH } from '@/units/menu';
import { SectionHeading } from '@/units/section-heading';
import { dueClause, minutesText } from '@/units/set-line/dates';
import { Sparkline } from '@/units/sparkline';
import { TopBar } from '@/units/top-bar';
import { ErrorNotice, type ErrorWords } from '@/units/error-notice';
import { MemoryArea, type MemoryActions } from '@/units/memory';
import { SAMPLE_ACTIONS, type CourseActions } from './actions';
import { ReadRow } from './read';
import { MaterialRow, NameField, SetRow } from './rows';
import type { CourseData, CourseSet } from './sample';

/** To do by due date, undated last; the finished apart. */
function split(sets: readonly CourseSet[]) {
  const stamp = (s: CourseSet) => s.due?.getTime() ?? Infinity;
  return {
    todo: sets
      .filter((s) => s.finished !== true)
      .sort((a, b) => stamp(a) - stamp(b)),
    done: sets.filter((s) => s.finished === true),
  };
}

/** Only PDFs for now: what the server can read in. */
const PDF = '.pdf,application/pdf';

/** Add assignment asks which: a sheet to read, or an empty one to type its
 *  problems into (course-d35). */
function AddAssignment({
  onSheet,
  onEmpty,
}: {
  onSheet: () => void;
  onEmpty: () => void;
}) {
  const [at, setAt] = useState<{ x: number; y: number }>();
  const box = useRef<HTMLDivElement>(null);
  return (
    <div ref={box} data-menu-trigger={at ? 'open' : 'closed'}>
      <Button
        icon={Plus}
        onPress={() => {
          const r = box.current?.getBoundingClientRect();
          setAt((was) =>
            was || !r
              ? undefined
              : { x: r.right - MENU_WIDTH, y: r.bottom + 4 },
          );
        }}
      >
        Add assignment
      </Button>
      {at && (
        <Menu
          at={at}
          label="Add assignment"
          groups={[
            {
              items: [
                { id: 'sheet', label: 'From an assignment sheet' },
                { id: 'empty', label: 'Type the problems yourself' },
              ],
            },
          ]}
          onClose={() => {
            setAt(undefined);
          }}
          onPick={(id) => {
            setAt(undefined);
            if (id === 'sheet') onSheet();
            else onEmpty();
          }}
        />
      )}
    </div>
  );
}

/** The Add at the right end of a list's heading line (course-d27). */
function AddButton({
  label,
  blocked,
  onPick,
}: {
  label: string;
  /** Why it can't be done yet (C5). */
  blocked?: string;
  onPick: () => void;
}) {
  return (
    <Button icon={Plus} notReady={blocked} onPress={onPick}>
      {label}
    </Button>
  );
}

/** The line under the name says only what the list cannot: when the next set
 *  is due, as "Next due Thu". With nothing dated it is empty, and the Work
 *  list says "Nothing to do" (course-d26). With one assignment to do, its row
 *  already says the date, so the line stays empty, its height kept (course-d30). */
function standing(todo: readonly CourseSet[], today: Date): string {
  if (todo.length === 1) return '';
  const dated = todo.flatMap((s) => (s.due ? [s.due] : []));
  const next = dated.sort((a, b) => a.getTime() - b.getTime())[0] as
    | Date
    | undefined;
  if (!next) return '';
  const due = dueClause(next, today);
  return `${due.overdue ? 'Was' : 'Next'} ${due.text}`;
}

const figureOf = (value: string) => (
  <p className="ds-heading ds-tabular text-(--ds-fg)">{value}</p>
);

const small = 'ds-small truncate text-(--ds-fg-muted)';

/** The stats box, as Home's: the heatmap and this week beside it, with the
 *  questions done and the cost so far under the bars. A course with no study
 *  keeps the box and says so, at the same height (course-d18). */
function Stats({ course, today }: { course: CourseData; today: Date }) {
  const day = studyDay(today);
  const s = homeStats(course.study, day);
  const none = s.days.every((d) => d.minutes === 0) && course.cost === 0;
  const total = course.study.reduce(
    (n, d) => n + d.courses.reduce((m, c) => m + c.minutes, 0),
    0,
  );
  const timeChange = changeOf(s.time.week, s.time.last);
  const questionsChange = changeOf(s.questions.week, s.questions.last);
  return (
    <Beside
      heatmap={<Heatmap days={course.study} today={day} weeks={WEEKS} grow />}
      week={
        <>
          <Caption>
            {total === 0 ? (
              <>
                <p className="ds-body text-(--ds-fg)">No study time yet</p>
                <p className="ds-small text-(--ds-fg-muted)">It shows here</p>
              </>
            ) : (
              <>
                <p className="ds-body ds-tabular text-(--ds-fg)">
                  {minutesText(s.time.week)}{' '}
                  <span className="text-(--ds-fg-muted)">this week</span>
                </p>
                <p className="ds-small ds-tabular flex flex-wrap items-center gap-x-2 text-(--ds-fg-muted)">
                  {`Last week by now: ${minutesText(s.time.last)}`}
                  {timeChange && <ChangeText change={timeChange} />}
                </p>
              </>
            )}
          </Caption>
          <div className="min-h-0 flex-1">
            <BarChart
              bars={s.days.map((d) => ({
                label: WEEKDAY.format(d.date),
                value: d.minutes,
                tip: `${DAY.format(d.date)}\n${d.minutes > 0 ? minutesText(d.minutes) : 'No time studied'}`,
                today: d.today,
                future: d.future,
              }))}
            />
          </div>
          <Rows>
            <Row
              first
              figure={figureOf(String(s.questions.week))}
              label={
                <p className="ds-small flex items-center gap-x-2 whitespace-nowrap text-(--ds-fg-muted)">
                  <span>Problems done</span>
                  {questionsChange && <ChangeText change={questionsChange} />}
                </p>
              }
              caption={
                <Moved text={`Last week by now: ${String(s.questions.last)}`} />
              }
              trailing={<Sparkline values={s.spark.questions} height={28} />}
            />
            <Row
              figure={figureOf(money(course.cost))}
              label={<p className={small}>Cost so far</p>}
              caption={
                <Moved
                  text={
                    none
                      ? 'Nothing spent yet'
                      : `${money(course.monthCost)} this month`
                  }
                />
              }
              trailing={<Sparkline values={course.costSpark} height={28} />}
            />
          </Rows>
        </>
      }
    />
  );
}

const DAY = new Intl.DateTimeFormat('en-US', {
  weekday: 'short',
  month: 'short',
  day: 'numeric',
});
const WEEKDAY = new Intl.DateTimeFormat('en-US', { weekday: 'short' });

/** The course page, loaded or as its quiet form: the name, when the link
 *  carried it, under the top bar, and nothing past it (loading D2). A failed
 *  read keeps that and says so under the name (A3). */
export function CoursePage({
  course,
  name: known,
  failed,
  today,
  unfolded,
  workHref,
  materialsHref,
  textbooksHref = materialsHref,
  memoriesHref = '#',
  homeHref = '/',
  settingsHref = '/settings',
  actions = SAMPLE_ACTIONS,
  memoryActions,
  cantAdd,
  onRetry,
  loading,
}: Waits<
  {
    /** The course's name, from the link that was clicked; drawn while the
     *  course loads. */
    name?: string;
    /** Why the course could not be read: said under its name. */
    failed?: ErrorWords;
    /** The moment due dates count from. */
    today: Date;
    /** Opens every fold (the design page only). */
    unfolded?: boolean;
    /** Where Work's "Show all" goes. */
    workHref: string;
    /** Where Materials' "Show all" goes. */
    materialsHref: string;
    /** Where Textbooks' "Show all" goes; Materials' when left out. */
    textbooksHref?: string;
    /** Where the memories' "Show all" goes. */
    memoriesHref?: string;
    homeHref?: string;
    settingsHref?: string;
    actions?: CourseActions;
    /** What the memories’ rows and field do. */
    memoryActions?: MemoryActions;
    /** Why no material can be added now, said at the button. */
    cantAdd?: string;
    /** Reads the course again; absent when that can't help. */
    onRetry?: () => void;
  },
  { course: CourseData }
>) {
  const [side, setSide] = useState('todo');
  const [renaming, setRenaming] = useState(false);
  const [naming, setNaming] = useState(false);
  const [dropping, setDropping] = useState(false);
  const sheets = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLInputElement>(null);

  const name = course?.name ?? known ?? '';
  // What is drawn past the name: the course, once it is in and read.
  const body = loading === true || failed !== undefined ? undefined : course;
  const { todo, done } = split(body?.sets ?? []);
  const reads = body?.reads ?? [];
  const textbooks = (body?.materials ?? []).filter((m) => m.textbook === true);
  const others = (body?.materials ?? []).filter((m) => m.textbook !== true);
  const switchProps =
    done.length > 0
      ? {
          states: [
            { id: 'todo', label: 'To do', count: todo.length },
            { id: 'done', label: 'Done', count: done.length },
          ],
        }
      : {};
  // A list with no finished set has no switch and stays on To do; the list
  // never switches by itself.
  const shownSide = done.length > 0 ? side : 'todo';
  if (side !== shownSide) setSide(shownSide);

  const K = KEYS.course;
  useCommands(
    body === undefined
      ? []
      : [
          {
            id: 'read.start',
            name: 'Add an assignment from a sheet',
            key: K['read.start'],
            run: () => sheets.current?.click(),
          },
          {
            id: 'set.add',
            name: 'Add an assignment by hand',
            key: K['set.add'],
            run: () => {
              setNaming(true);
            },
          },
          {
            id: 'material.add',
            name: 'Add material',
            key: K['material.add'],
            run: () => files.current?.click(),
          },
          {
            id: 'course.rename',
            name: 'Rename the course',
            key: K['course.rename'],
            run: () => {
              setRenaming(true);
            },
          },
          {
            id: 'course.remove',
            name: 'Remove the course',
            key: K['course.remove'],
            run: actions.remove,
          },
        ],
  );

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    setDropping(false);
    const dropped = Array.from(e.dataTransfer.files);
    if (body && dropped.length > 0) actions.addMaterials(dropped);
  };
  const picker = (
    ref: React.RefObject<HTMLInputElement | null>,
    add: (picked: readonly File[]) => void,
  ) => (
    <input
      ref={ref}
      type="file"
      accept={PDF}
      multiple
      hidden
      onChange={(e) => {
        const picked = Array.from(e.target.files ?? []);
        e.target.value = '';
        if (picked.length > 0) add(picked);
      }}
    />
  );
  const shownSets = shownSide === 'done' ? done : todo;

  return (
    <div>
      <TopBar
        homeHref={homeHref}
        settingsHref={settingsHref}
        path={name === '' ? [] : [{ label: name }]}
      />
      <div className="px-(--ds-gutter) pb-16">
        <div
          className={`@container mx-auto max-w-(--ds-page-width) rounded-(--ds-radius-control) ${dropping ? 'outline-2 outline-dashed outline-(--ds-accent)' : ''}`}
          onDragOver={(e) => {
            e.preventDefault();
            setDropping(true);
          }}
          onDragLeave={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null))
              setDropping(false);
          }}
          onDrop={onDrop}
        >
          {picker(sheets, actions.addSheets)}
          {picker(files, actions.addMaterials)}
          <div className="ds-room-display">
            <div className="flex min-w-0 items-start justify-between gap-4">
              {renaming ? (
                <div className="min-w-0 flex-1">
                  <NameField
                    value={name}
                    inline="heading"
                    onRename={actions.rename}
                    onClose={() => {
                      setRenaming(false);
                    }}
                  />
                </div>
              ) : (
                <h1 className="ds-display min-w-0 text-(--ds-fg) [overflow-wrap:anywhere]">
                  {name}
                </h1>
              )}
              <div className="shrink-0 pt-2">
                <MoreMenu
                  label={`More for ${name}`}
                  items={[
                    { id: 'rename', label: 'Rename' },
                    { id: 'remove', label: 'Remove course', danger: true },
                  ]}
                  onSelect={(id) => {
                    if (id === 'rename') setRenaming(true);
                    else actions.remove();
                  }}
                />
              </div>
            </div>
            <Arrives screen="course" ready={body !== undefined}>
              {body && (
                <p className="ds-body mt-2 min-h-(--ds-body-line) text-(--ds-fg-muted) [overflow-wrap:anywhere]">
                  {standing(todo, today)}
                </p>
              )}
            </Arrives>
          </div>
          <Arrives screen="course" ready={loading !== true}>
            {failed && (
              <ErrorNotice
                error={failed}
                actions={
                  onRetry ? [{ label: 'Try again', onPress: onRetry }] : []
                }
              />
            )}
            {body && (
              <>
                {/* The work first, then the stats box, then memories
                (course-d31): the assignment is above the fold. */}
                <div className="space-y-10">
                  {(body.waiting ?? []).length > 0 && (
                    <div className="space-y-2">
                      {body.waiting?.map((w) => (
                        <ErrorNotice
                          key={w.what}
                          variant="line"
                          error={w}
                          actions={[
                            {
                              label: 'Open Settings',
                              onPress: actions.openSettings,
                            },
                          ]}
                        />
                      ))}
                    </div>
                  )}
                  <div>
                    <SectionHeading
                      count={
                        done.length === 0 && todo.length > 0
                          ? countBeside(todo.length)
                          : undefined
                      }
                      button={
                        <AddAssignment
                          onSheet={() => {
                            sheets.current?.click();
                          }}
                          onEmpty={() => {
                            setNaming(true);
                          }}
                        />
                      }
                    >
                      Assignments
                    </SectionHeading>
                    {/* Sheets on their way in sit apart, over the list: they
                    are not assignments yet (course-d36). */}
                    {reads.length > 0 && (
                      <div className="mt-3">
                        <List>
                          {reads.map((r) => (
                            <ReadRow
                              // Read again, its lines are new: start over.
                              key={`${r.id}-${String(r.groups !== undefined)}`}
                              read={r}
                              today={today}
                              actions={actions}
                            />
                          ))}
                        </List>
                      </div>
                    )}
                    <div className="mt-3">
                      <List
                        {...switchProps}
                        state={shownSide}
                        onState={setSide}
                        cap={naming ? LIST_CAP + 1 : LIST_CAP}
                        showAllHref={workHref}
                        empty={
                          body.sets.length === 0
                            ? 'No assignments yet. Add an assignment sheet.'
                            : shownSide === 'done'
                              ? 'Nothing done yet'
                              : 'Nothing to do'
                        }
                      >
                        {naming && (
                          <NewRow
                            key="new"
                            label="Assignment name"
                            placeholder="Name, such as Problem set 4"
                            onAdd={actions.addSet}
                            onClose={() => {
                              setNaming(false);
                            }}
                          />
                        )}
                        {shownSets.map((s) => (
                          <SetRow
                            key={s.id}
                            set={s}
                            today={today}
                            actions={actions}
                          />
                        ))}
                      </List>
                    </div>
                  </div>

                  {textbooks.length > 0 && (
                    <div>
                      <SectionHeading count={countBeside(textbooks.length)}>
                        Textbooks
                      </SectionHeading>
                      <div className="mt-3">
                        <List cap={LIST_CAP} showAllHref={textbooksHref}>
                          {textbooks.map((m) => (
                            <MaterialRow
                              key={m.id}
                              material={m}
                              actions={actions}
                            />
                          ))}
                        </List>
                      </div>
                    </div>
                  )}

                  <div>
                    <SectionHeading
                      count={countBeside(others.length)}
                      button={
                        <AddButton
                          label="Add material"
                          blocked={cantAdd}
                          onPick={() => {
                            files.current?.click();
                          }}
                        />
                      }
                    >
                      Materials
                    </SectionHeading>
                    <div className="mt-3">
                      <List
                        cap={LIST_CAP}
                        showAllHref={materialsHref}
                        empty={
                          textbooks.length === 0
                            ? 'No materials yet. Add a textbook or slides.'
                            : 'Nothing besides the textbooks yet'
                        }
                      >
                        {others.map((m) => (
                          <MaterialRow
                            key={m.id}
                            material={m}
                            actions={actions}
                          />
                        ))}
                      </List>
                    </div>
                  </div>
                </div>

                <div className="mt-16">
                  <Stats course={body} today={today} />
                </div>

                <div className="mt-10">
                  {/* Always here, so the first memory has somewhere to be
                  typed (memory-d9). */}
                  <Fold
                    label={
                      body.memories.length === 0
                        ? 'Tell PSet how you like things explained'
                        : `PSet remembers ${plural(body.memories.length, 'thing', 'things')}`
                    }
                    defaultOpen={unfolded}
                  >
                    <MemoryArea
                      titled={false}
                      memories={body.memories}
                      actions={memoryActions}
                      showAllHref={memoriesHref}
                    />
                  </Fold>
                </div>
              </>
            )}
          </Arrives>
        </div>
      </div>
    </div>
  );
}
