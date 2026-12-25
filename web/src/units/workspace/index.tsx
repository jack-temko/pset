import { useEffect, useState } from 'react';

import { Ask } from '@/units/ask';
import { SampleAsk } from '@/units/ask/chat';
import { HISTORY } from '@/units/ask/sample';
import type { MenuGroup } from '@/units/menu';
import { Material } from '@/units/material';
import { pageMemory as materialMemory } from '@/units/material/memory';
import { bookOf, boxOfProblem } from '@/units/material/sample';
import { pdfOf, type Box } from '@/units/material/types';
import { Work } from '@/units/work';
import { SampleWork, type Marks } from '@/units/work/sample-work';
import { pageMemory } from '@/units/work/memory';
import type { WorkSet } from '@/units/work/sets';

import {
  aboutOf,
  materialOf,
  problemOf,
  setOf,
  tabLabel,
  type Course,
  type CourseSet,
} from './course';
import * as m from './model';
import { Shell } from './shell';

export { SIDE_MIN } from './shell';

const SIDES = [0, 1] as const;

/** What a side's + menu offers (workspace-d10): the course's materials, its
 *  other sets, and Ask. */
function offer(course: Course, st: m.State): MenuGroup[] {
  const open = new Set(
    SIDES.flatMap((s) => st.sides[s])
      .filter((t) => t.kind === 'set')
      .map((t) => t.ref),
  );
  const sets = course.sets.filter((s) => !open.has(s.id));
  return [
    {
      label: 'Materials',
      items: course.materials.map((x) => ({ id: `m:${x.id}`, label: x.name })),
    },
    ...(sets.length > 0
      ? [
          {
            label: 'Assignments',
            items: sets.map((s) => ({ id: `s:${s.id}`, label: s.name })),
          },
        ]
      : []),
    { items: [{ id: 'a', label: 'Ask' }] },
  ];
}

function pick(id: string): m.Spec {
  if (id === 'a') return { kind: 'ask', ref: '' };
  const [k, ref] = id.split(':');
  return k === 'm' ? { kind: 'material', ref, page: 1 } : { kind: 'set', ref };
}

/** The workspace (S5 to S9, W1 to W15): the top bar with the path, then two
 *  sides under it, each with its own tabs, split by a divider. Everything open
 *  is one `State` (the address would hold it); it reads sample data until the
 *  panes are designed. Desktop only: there is no layout for a narrow window
 *  (workspace-d8). */
export function Workspace({
  course,
  initial,
  loading,
  today,
  onChange,
  homeHref = '/',
  courseHref = '#',
  settingsHref = '/settings',
}: {
  course: Course;
  initial: m.State;
  /** Which sides are still loading their pane; the tab row never waits. */
  loading?: { left?: boolean; right?: boolean };
  onChange?: (state: m.State) => void;
  /** The day "Due soon" counts from (the design page and tests). */
  today?: Date;
  homeHref?: string;
  courseHref?: string;
  settingsHref?: string;
}) {
  const [st, setState] = useState(initial);
  /** Where the student was in each set (S8) and what they marked: both outlive
   *  the pane, which is closed and rebuilt as tabs switch and move. */
  const [memory] = useState(pageMemory);
  const [marks, setMarks] = useState<Record<string, Marks>>({});
  /** The problem whose box the material outlines (P11), and which tab. */
  const [box, setBox] = useState<{ tab: string; problem: string; n: number }>();
  /** Each material tab's place (M8), and the box being drawn, if any (M11). */
  const [places] = useState(materialMemory);
  const [boxing, setBoxing] = useState<{
    tab: string;
    problem: string;
    label: string;
    page: number;
    /** Drawn so far; kept here so a tab switch mid-boxing loses nothing. */
    boxes: readonly Box[];
  }>();
  /** The boxes Done kept, by problem. Sample only (A5): the server saves
   *  them once the pane is wired, and a page link then flashes them. */
  const [drawn, setDrawn] = useState<Record<string, readonly Box[]>>({});
  // A flash is a moment: once it is over the request is spent, so a tab
  // that is closed and opened again does not flash.
  const flashN = box?.n;
  useEffect(() => {
    if (flashN === undefined) return;
    const t = setTimeout(() => {
      setBox(undefined);
    }, 2000);
    return () => {
      clearTimeout(t);
    };
  }, [flashN]);
  const apply = (f: (s: m.State) => m.State) => {
    const next = f(st);
    setState(next);
    onChange?.(next);
  };

  const showingSet = m.showing(st).find((t) => t.kind === 'set');
  const anySet = SIDES.flatMap((s) => st.sides[s]).find(
    (t) => t.kind === 'set',
  );
  const current = setOf(course, (showingSet ?? anySet)?.ref ?? '');
  const path = [
    current ? { label: course.name, href: courseHref } : { label: course.name },
    ...(current ? [{ label: current.name }] : []),
  ];

  /** Turns the book's tab to a page, opening one if needed (workspace-d8),
   *  and returns the tab that now shows it. */
  const showMaterial = (side: m.Side, ref: string, page: number) => {
    const next = m.follow(st, side, ref, page);
    apply(() => next);
    return [m.other(side), side]
      .map((x) => m.openTab(next, x))
      .find((t) => t?.kind === 'material' && t.ref === ref && t.page === page)
      ?.id;
  };

  /** "Box one on the page" (M11): the material turns to the problem's page
   *  and goes into boxing mode. */
  const startBoxing = (side: m.Side, set: CourseSet, problem: string) => {
    const p = set.problems.find((x) => x.id === problem);
    if (!p) return;
    const page = pdfOf(bookOf(set.material), p.page ?? 1);
    const tab = showMaterial(side, set.material, page);
    if (tab)
      setBoxing({
        tab,
        problem,
        label: p.label,
        page,
        boxes: drawn[problem] ?? [],
      });
  };

  /** What the material flashes for a page link: the box the student drew for
   *  the problem (the first one, if several), else the sample's. */
  const flashOf = (
    page: number,
    shown: { problem: string; n: number },
    boxes: readonly Box[] | undefined,
  ) => {
    const first = boxes?.[0];
    return first
      ? {
          page: first.pdf,
          box: first,
          n: shown.n,
        }
      : { page, box: boxOfProblem(shown.problem), n: shown.n };
  };

  const body = (side: m.Side, tab: m.Tab) => {
    const wait = side === 0 ? loading?.left : loading?.right;
    if (tab.kind === 'set') {
      const set = setOf(course, tab.ref);
      if (wait || !set)
        return (
          <div className="px-6">
            <Work loading />
          </div>
        );
      const work: WorkSet = { ...set, ...marks[set.id] };
      return (
        <div className="px-6">
          <SampleWork
            key={set.id}
            set={work}
            memory={memory}
            today={today}
            onChange={(next) => {
              setMarks((all) => ({ ...all, [set.id]: next }));
            }}
            onOpenPage={(page, problem) => {
              const tab = showMaterial(
                side,
                set.material,
                pdfOf(bookOf(set.material), page),
              );
              if (tab)
                setBox((b) => ({
                  tab,
                  problem,
                  n: (b?.n ?? 0) + 1,
                }));
            }}
            onBox={(problem) => {
              if (problem) startBoxing(side, set, problem);
            }}
            onFix={(fix, problem) => {
              if (fix === 'box') startBoxing(side, set, problem);
            }}
            onAsk={(problem) => {
              apply((s) => m.askAbout(s, side, problem));
            }}
            onBackToCourse={() => {
              // The course screen is not a unit yet; the link does nothing here.
            }}
          />
        </div>
      );
    }
    if (tab.kind === 'material') {
      if (wait)
        return (
          <Material
            loading
            name={materialOf(course, tab.ref)?.name ?? tab.ref}
            tabId={tab.id}
          />
        );
      const shown = box?.tab === tab.id ? box : undefined;
      const problem = shown && problemOf(course, shown.problem);
      return (
        <Material
          key={tab.id}
          name={materialOf(course, tab.ref)?.name ?? tab.ref}
          book={bookOf(tab.ref)}
          tabId={tab.id}
          memory={places}
          page={tab.page ?? 1}
          flash={
            shown && problem
              ? flashOf(
                  pdfOf(bookOf(tab.ref), problem.page ?? 1),
                  shown,
                  drawn[shown.problem],
                )
              : undefined
          }
          boxing={
            boxing?.tab === tab.id
              ? { label: boxing.label, page: boxing.page }
              : undefined
          }
          startBoxes={boxing?.tab === tab.id ? boxing.boxes : undefined}
          onBoxes={(boxes) => {
            setBoxing((b) => b && { ...b, boxes });
          }}
          onPage={(page) => {
            apply((s) => m.setPage(s, tab.id, page));
          }}
          onDone={(boxes) => {
            if (boxing) setDrawn((d) => ({ ...d, [boxing.problem]: boxes }));
            setBoxing(undefined);
          }}
          onCancel={() => {
            setBoxing(undefined);
          }}
        />
      );
    }
    if (wait) return <Ask loading course={course.name} />;
    return (
      <SampleAsk
        key={tab.id}
        course={course.name}
        turns={HISTORY}
        about={aboutOf(course, tab.problem)}
        focusBox={tab.problem !== undefined}
        onPage={(ref, page) => {
          showMaterial(side, ref, pdfOf(bookOf(ref), page));
        }}
      />
    );
  };

  return (
    <Shell
      state={st}
      onState={apply}
      path={path}
      labelOf={(t) => tabLabel(course, t)}
      add={offer(course, st)}
      onAdd={(side, id) => {
        apply((s) => m.add(s, side, pick(id)));
      }}
      body={body}
      homeHref={homeHref}
      settingsHref={settingsHref}
    />
  );
}
