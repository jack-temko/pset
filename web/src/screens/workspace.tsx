import { useContext, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';

import { get } from '@/api/client';
import type { Material } from '@/api/gen/material';
import type { Detail, Find, Question } from '@/api/gen/work';
import { useLiveData } from '@/data/live';
import { currentPlace, readPlaces } from '@/data/places';
import { useRead } from '@/data/read';
import {
  courseDef,
  materialDef,
  materialsOf,
  setsOf,
  useList,
  useThing,
  useThings,
} from '@/data/resources';
import { useStudyTime, type Doing } from '@/data/time';
import { boxAround, drawnBoxes, problemMemory, wireBoxes } from '@/data/work';
import { act } from '@/data/said';
import {
  bookOf,
  keepSides,
  lastPage,
  opened,
  sidesOf,
  tabMemory,
  type Asked,
} from '@/data/workspace';
import { CommandsContext } from '@/lib/commands';
import { ErrorNotice } from '@/units/error-notice';
import type { Memory } from '@/units/material/memory';
import {
  pageLabel,
  type Box as Drawn,
  type Rect,
} from '@/units/material/types';
import type { MenuGroup } from '@/units/menu';
import { TopBar } from '@/units/top-bar';
import * as m from '@/units/workspace/model';
import { Shell } from '@/units/workspace/shell';

import { Frame } from './frame';
import { courseHref, HOME, SETTINGS } from './hrefs';
import { MaterialTab } from './material';
import { WorkTab } from './work';

const sidesPlace = (courseId: string) =>
  ({ ownerKind: 'course', ownerId: courseId, kind: 'sides' }) as const;

/** Where a set's work points: the page its problem was found on, else the
 *  sheet it came from, else the course's first textbook, or first material
 *  while PSet hasn't told yet which is one. */
async function besideSet(
  id: string,
  materials: readonly Material[],
): Promise<{ ref: string; page: number } | undefined> {
  const d = await get<Detail>(`/api/sets/${id}`);
  const at = currentPlace({
    ownerKind: 'set',
    ownerId: id,
    kind: 'problem',
  })?.questionId;
  const here =
    d.questions.find((q) => q.id === at) ??
    d.questions.find((q) => !q.done) ??
    d.questions.at(0);
  const find = d.finds.find((f) => f.questionId === here?.id);
  if (find?.materialId !== undefined && find.materialId !== '') {
    return { ref: find.materialId, page: find.page ?? 1 };
  }
  const ref =
    d.set.sheetId ?? (materials.find((x) => x.textbook) ?? materials.at(0))?.id;
  if (ref === undefined || ref === '') return undefined;
  await readPlaces([{ kind: 'material', id: ref }]);
  return { ref, page: lastPage(ref) };
}

/**
 * The workspace on the new backend (`/courses/:id/work`): what was open in
 * the course, as it was left, with what the link asked for shown. What is
 * open is kept on the server as it changes, not in the address: a link
 * carries only what it opens.
 */
export function WorkspaceScreen() {
  const { id = '' } = useParams();
  return <Loading key={id} courseId={id} />;
}

/** Reads what the arrangement needs before anything is drawn: a tab opens
 *  where it was left, so it must know where that is. */
function Loading({ courseId }: { courseId: string }) {
  useLiveData();
  const [query] = useSearchParams();
  const course = useThing(courseDef, courseId);
  const materials = useList(materialsOf(courseId));
  const sets = useList(setsOf(courseId));
  const asked = useMemo((): Asked => {
    const page = Number(query.get('page'));
    return {
      set: query.get('set') ?? undefined,
      material: query.get('material') ?? undefined,
      page: page >= 1 ? Math.floor(page) : undefined,
    };
  }, [query]);
  const ready =
    course.state === 'ready' &&
    materials.state === 'ready' &&
    sets.state === 'ready';
  const failed = [course, materials, sets]
    .flatMap((s) => (s.state === 'failed' ? [s.error] : []))
    .at(0);
  const gone = course.state === 'gone';
  if (failed !== undefined || gone) {
    return (
      <Frame title={undefined}>
        <TopBar homeHref={HOME} settingsHref={SETTINGS} edge="workspace" />
        <div className="p-6">
          <ErrorNotice
            error={
              failed ?? {
                what: 'That course isn’t there.',
                why: 'It was removed, or the link is out of date.',
              }
            }
            actions={
              failed
                ? [
                    {
                      label: 'Try again',
                      onPress: () => {
                        window.location.reload();
                      },
                    },
                  ]
                : []
            }
          />
        </div>
      </Frame>
    );
  }
  return (
    <Frame title={course.state === 'ready' ? course.value.name : undefined}>
      {ready ? (
        <Opening
          courseId={courseId}
          name={course.value.name}
          materials={materials.items}
          sets={sets.items}
          asked={asked}
        />
      ) : (
        <TopBar homeHref={HOME} settingsHref={SETTINGS} edge="workspace" />
      )}
    </Frame>
  );
}

interface Known {
  courseId: string;
  name: string;
  materials: readonly Material[];
  sets: readonly Detail['set'][];
  asked: Asked;
}

function Opening(p: Known) {
  const [initial] = useRead(async (): Promise<m.State> => {
    await readPlaces([
      { kind: 'course', id: p.courseId },
      ...(p.asked.set === undefined
        ? []
        : [{ kind: 'set' as const, id: p.asked.set }]),
    ]);
    const place = currentPlace(sidesPlace(p.courseId));
    const open = (place?.sides ?? [])
      .flatMap((s) => s.tabs)
      .flatMap((t) =>
        t.kind === 'material' && t.thingId !== undefined ? [t.thingId] : [],
      );
    const wanted = [...open, ...(p.asked.material ? [p.asked.material] : [])];
    await readPlaces(
      [...new Set(wanted)].map((id) => ({ kind: 'material' as const, id })),
    );
    const st = sidesOf(
      place,
      // A material off the course's list may still be open (a sheet, a
      // removed one a set uses), and its pane says so if it is gone. Ask
      // comes with track 6.
      (kind, id) =>
        kind === 'material' ||
        (kind === 'set' && p.sets.some((s) => s.id === id)),
      lastPage,
    );
    const beside =
      p.asked.set !== undefined &&
      m.holding(st, 'set', p.asked.set) === undefined
        ? await besideSet(p.asked.set, p.materials).catch(() => undefined)
        : undefined;
    return opened(st, p.asked, beside);
  });
  if (initial.state !== 'ready') {
    return <TopBar homeHref={HOME} settingsHref={SETTINGS} edge="workspace" />;
  }
  return <Open {...p} initial={initial.value} />;
}

function Open({
  courseId,
  name,
  materials,
  sets,
  asked,
  initial,
}: Known & { initial: m.State }) {
  const navigate = useNavigate();
  const [st, setState] = useState(initial);
  // Kept from the first: the arrangement a link made is the one to come
  // back to.
  useEffect(() => {
    keepSides(courseId, st);
  }, [courseId, st]);
  // The link has done its work. Left in the address, a reload would do it
  // again over whatever was opened since.
  const linked = asked.set !== undefined || asked.material !== undefined;
  useEffect(() => {
    if (linked)
      void navigate(`${courseHref(courseId)}/work`, { replace: true });
  }, [linked, courseId, navigate]);

  const memories = useRef(new Map<string, Memory>());
  const memoryOf = (id: string) => {
    const have = memories.current.get(id);
    if (have) return have;
    const made = tabMemory(id);
    memories.current.set(id, made);
    return made;
  };

  const [work] = useState(problemMemory);

  /** The box a page link outlines, in the tab it turned; spent after 2 s, so
   *  a tab closed and opened again doesn't flash. */
  const [flash, setFlash] = useState<{
    tab: string;
    page: number;
    box: Rect;
    n: number;
  }>();
  const flashN = flash?.n;
  useEffect(() => {
    if (flashN === undefined) return;
    const t = setTimeout(() => {
      setFlash(undefined);
    }, 2000);
    return () => {
      clearTimeout(t);
    };
  }, [flashN]);
  const links = useRef(0);
  const openFind = (side: m.Side, find: Find) => {
    const { materialId: ref, page } = find;
    if (ref === undefined || page === undefined) return;
    const next = m.follow(st, side, ref, page);
    setState(next);
    const tab = m
      .showing(next)
      .find((t) => t.kind === 'material' && t.ref === ref && t.page === page);
    // The box is on the version it was found on: another one's page may hold
    // something else there.
    const box =
      matOf(ref)?.versionId === find.versionId
        ? boxAround(find.boxes, page)
        : undefined;
    if (tab && box) {
      setFlash({ tab: tab.id, page, box, n: ++links.current });
    }
  };

  /** The boxing going on: in which tab, for which problem (or a new one of
   *  the set), and what is drawn so far, so leaving the tab loses nothing. */
  const [boxing, setBoxing] = useState<{
    tab: string;
    setId: string;
    question?: string;
    label: string;
    page?: number;
    boxes: readonly Drawn[];
  }>();
  const startBoxing = async (
    side: m.Side,
    setId: string,
    q: Question | undefined,
    find: Find | undefined,
  ) => {
    // On the page it was found on; else in the book in view, else the
    // textbook, where the student is.
    const seen = m.showing(st).find((t) => t.kind === 'material');
    const ref =
      find?.materialId ?? seen?.ref ?? (textbook ?? materials.at(0))?.id;
    if (ref === undefined) return;
    await readPlaces([{ kind: 'material', id: ref }]);
    const page =
      find?.page ??
      (seen?.ref === ref ? seen.page : undefined) ??
      lastPage(ref);
    const next = m.follow(st, side, ref, page);
    setState(next);
    const tab = m
      .showing(next)
      .find((t) => t.kind === 'material' && t.ref === ref);
    if (tab === undefined) return;
    setBoxing({
      tab: tab.id,
      setId,
      question: q?.id,
      label:
        q === undefined
          ? 'the problem'
          : q.label === '' || !q.find
            ? 'this problem'
            : q.label,
      page,
      boxes: q ? drawnBoxes(q, matOf(ref)?.versionId ?? '') : [],
    });
  };
  const endBoxing = (tab: m.Tab, drawn: readonly Drawn[]) => {
    const versionId = matOf(tab.ref)?.versionId;
    if (boxing === undefined || versionId === undefined) return;
    const boxes = wireBoxes(drawn);
    void (
      boxing.question === undefined
        ? act('question.box', { setId: boxing.setId, versionId, boxes })
        : act('question.point_out', { id: boxing.question, versionId, boxes })
    ).then((done) => {
      // Refused, the boxes stay: the toast says what is wrong with them.
      if (done !== undefined) setBoxing(undefined);
    });
  };

  // Study time goes to what the student last touched: a problem in the
  // work, or reading in a material.
  // The side last touched also takes the keys, when both hold an assignment.
  const [touched, setTouched] = useState<m.Side>();
  const keyed =
    touched !== undefined && m.openTab(st, touched)?.kind === 'set'
      ? touched
      : m.openTab(st, 1)?.kind === 'set'
        ? 1
        : 0;
  const sink = useContext(CommandsContext);
  const problem = useRef(new Map<string, string | undefined>());
  useStudyTime(courseId, (): Doing | undefined => {
    const tab =
      (touched === undefined ? undefined : m.openTab(st, touched)) ??
      m.showing(st).find((t) => t.kind === 'set') ??
      m.showing(st).at(0);
    if (tab === undefined) return undefined;
    if (tab.kind === 'ask') return { kind: 'asking' };
    return tab.kind === 'material'
      ? { kind: 'reading' }
      : { kind: 'homework', questionId: problem.current.get(tab.ref) };
  });

  const tabs = ([0, 1] as const).flatMap((s) => st.sides[s]);
  const openIds = [
    ...new Set(tabs.filter((t) => t.kind === 'material').map((t) => t.ref)),
  ];
  const openMats = useThings(materialDef, openIds);
  const matOf = (id: string) => {
    const i = openIds.indexOf(id);
    const it = i < 0 ? undefined : openMats.at(i);
    return it?.state === 'ready'
      ? it.value
      : materials.find((x) => x.id === id);
  };
  const textbook = materials.find((x) => x.textbook);
  const setOf = (id: string) => sets.find((s) => s.id === id);

  const labelOf = (t: m.Tab) => {
    if (t.kind === 'set') return { label: setOf(t.ref)?.title ?? 'Removed' };
    if (t.kind === 'ask') return { label: 'Ask' };
    const mat = matOf(t.ref);
    return mat === undefined
      ? { label: 'Material' }
      : {
          label: mat.title,
          note:
            mat.pageCount > 0 ? pageLabel(bookOf(mat), t.page ?? 1) : undefined,
        };
  };

  const add = ((): MenuGroup[] => {
    const group = (
      label: string,
      items: readonly { id: string; label: string }[],
    ) => (items.length > 0 ? [{ label, items }] : []);
    const item = (x: Material) => ({ id: `m:${x.id}`, label: x.title });
    return [
      ...group('Textbooks', materials.filter((x) => x.textbook).map(item)),
      ...group('Materials', materials.filter((x) => !x.textbook).map(item)),
      ...group(
        'Assignments',
        sets
          .filter((s) => m.holding(st, 'set', s.id) === undefined)
          .map((s) => ({ id: `s:${s.id}`, label: s.title })),
      ),
    ];
  })();
  const onAdd = (side: m.Side, picked: string) => {
    const ref = picked.slice(2);
    if (picked.startsWith('s:')) {
      setState((s) => m.add(s, side, { kind: 'set', ref }));
      return;
    }
    // Where a new tab starts is the material's last spot, once it is known.
    void readPlaces([{ kind: 'material', id: ref }]).then(() => {
      setState((s) =>
        m.add(s, side, { kind: 'material', ref, page: lastPage(ref) }),
      );
    });
  };

  const showing = m.showing(st).find((t) => t.kind === 'set');
  const current = setOf(
    (showing ?? tabs.find((t) => t.kind === 'set'))?.ref ?? '',
  );

  return (
    <div className="h-screen">
      <Shell
        state={st}
        onState={setState}
        path={[
          { label: name, href: courseHref(courseId) },
          ...(current ? [{ label: current.title }] : []),
        ]}
        labelOf={labelOf}
        add={add}
        onAdd={onAdd}
        homeHref={HOME}
        settingsHref={SETTINGS}
        body={(side, tab) => (
          <div
            className="h-full"
            onPointerDownCapture={() => {
              setTouched(side);
            }}
            onKeyDownCapture={() => {
              setTouched(side);
            }}
            onWheelCapture={() => {
              setTouched(side);
            }}
          >
            {tab.kind === 'material' ? (
              <MaterialTab
                key={tab.id}
                id={tab.ref}
                tabId={tab.id}
                memory={memoryOf(tab.ref)}
                page={tab.page}
                flash={flash?.tab === tab.id ? flash : undefined}
                boxing={
                  boxing?.tab === tab.id
                    ? { label: boxing.label, page: boxing.page }
                    : undefined
                }
                startBoxes={boxing?.tab === tab.id ? boxing.boxes : undefined}
                onBoxes={(boxes) => {
                  setBoxing((b) => b && { ...b, boxes });
                }}
                onDone={(boxes) => {
                  endBoxing(tab, boxes);
                }}
                onCancel={() => {
                  setBoxing(undefined);
                }}
                onPage={(page) => {
                  setState((s) => m.setPage(s, tab.id, page));
                }}
              />
            ) : tab.kind === 'set' ? (
              <CommandsContext.Provider
                value={side === keyed ? sink : undefined}
              >
                <WorkTab
                  key={tab.ref}
                  id={tab.ref}
                  memory={work}
                  pageText={(ref, pdf) => {
                    const mat = matOf(ref);
                    return mat === undefined
                      ? `PDF ${String(pdf)}`
                      : pageLabel(bookOf(mat), pdf);
                  }}
                  book={textbook && bookOf(textbook)}
                  onBox={(q, find) => {
                    void startBoxing(side, tab.ref, q, find);
                  }}
                  onOpenFind={(find) => {
                    openFind(side, find);
                  }}
                  onProblem={(q) => {
                    problem.current.set(tab.ref, q);
                  }}
                  onBackToCourse={() => void navigate(courseHref(courseId))}
                  onRemoved={() => {
                    setState((s) => m.close(s, tab.id));
                  }}
                />
              </CommandsContext.Provider>
            ) : null}
          </div>
        )}
      />
    </div>
  );
}
