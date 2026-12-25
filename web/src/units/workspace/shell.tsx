import { useRef, useState, type ReactNode } from 'react';

import { Divider } from '@/units/divider';
import type { MenuGroup } from '@/units/menu';
import { DropFill, Side } from '@/units/side';
import type { TabAction } from '@/units/tabs';
import { endDrag, useDraggedTab } from '@/units/tabs/drag';
import { TopBar, type PathItem } from '@/units/top-bar';

import * as m from './model';

/** The least width of a side; the divider stops here (workspace-d3). */
export const SIDE_MIN = 360;

const SIDES = [0, 1] as const;
const NAMES = ['Left side', 'Right side'] as const;

/** Whether a tab is the only one of the only side open. */
const onlyTab = (st: m.State, id: string) =>
  st.sides[0].length + st.sides[1].length === 1 && m.find(st, id) !== undefined;

/** The height of a side's tab row, which the split zones leave alone. */
const TAB_ROW = 45;

/** VS Code's thirds (workspace-d14): while a tab is dragged over the one open
 *  side's pane, its outer left third shows the fill over the left half and its
 *  outer right third over the right half; the middle third shows nothing and
 *  takes no drop. The tab row below it is left to its own insertion bar. */
function SplitZones({
  row,
  onDrop,
}: {
  row: React.RefObject<HTMLDivElement | null>;
  onDrop: (edge: m.Side) => void;
}) {
  const [zone, setZone] = useState<m.Side | null>(null);
  const at = (x: number): m.Side | null => {
    const r = row.current?.getBoundingClientRect();
    if (!r) return null;
    const f = (x - r.left) / r.width;
    return f < 1 / 3 ? 0 : f > 2 / 3 ? 1 : null;
  };
  return (
    <>
      <div
        onDragOver={(e) => {
          const z = at(e.clientX);
          setZone(z);
          if (z !== null) e.preventDefault();
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null))
            setZone(null);
        }}
        onDrop={(e) => {
          const z = at(e.clientX);
          setZone(null);
          if (z === null) return;
          e.preventDefault();
          onDrop(z);
        }}
        style={{ top: TAB_ROW }}
        className="absolute inset-x-0 bottom-0 z-20"
      />
      {zone !== null && (
        <div
          className={`pointer-events-none absolute inset-y-0 z-10 w-1/2 ${zone === 0 ? 'left-0' : 'right-0'}`}
        >
          <DropFill />
        </div>
      )}
    </>
  );
}

/** The workspace's two sides (S5, S6, W1 to W17) and nothing in them: the
 *  top bar with the path, the tabs, the divider, dragging a tab across. What
 *  is open is `state`; what a tab holds and is called, the caller says. The
 *  sample and the real screen are both this. */
export function Shell({
  state: st,
  onState,
  path,
  labelOf,
  add,
  onAdd,
  body,
  homeHref = '/',
  settingsHref = '/settings',
}: {
  state: m.State;
  /** The next state, from the newest one: two changes in one press both
   *  count. */
  onState: (change: (s: m.State) => m.State) => void;
  path: readonly PathItem[];
  /** A tab's words, with a dim note after them. */
  labelOf: (tab: m.Tab) => { label: string; note?: string };
  /** What a side's + menu offers, and what picking one does. */
  add: readonly MenuGroup[];
  onAdd: (side: m.Side, id: string) => void;
  /** The pane of a side's open tab. */
  body: (side: m.Side, tab: m.Tab) => ReactNode;
  homeHref?: string;
  settingsHref?: string;
}) {
  const row = useRef<HTMLDivElement>(null);
  const dragged = useDraggedTab();
  const apply = onState;

  const folded = m.foldedSide(st);
  const empty = st.sides[0].length === 0 && st.sides[1].length === 0;
  const shown = empty
    ? [0 as const]
    : SIDES.filter((s) => s !== folded && st.sides[s].length > 0);
  const both = shown.length === 2;

  const move = (x: number) => {
    const r = row.current?.getBoundingClientRect();
    if (!r) return;
    const lo = SIDE_MIN;
    const hi = r.width - SIDE_MIN - 1;
    const px = Math.max(lo, Math.min(x - r.left, Math.max(lo, hi)));
    apply((s) => m.setSplit(s, px / r.width));
  };

  const bodyOf = (side: m.Side) => {
    if (empty) {
      return (
        <p className="ds-small p-6 text-(--ds-fg-muted)">
          Nothing is open. Use + to open an assignment, a material or Ask.
        </p>
      );
    }
    const tab = m.openTab(st, side);
    return tab ? body(side, tab) : null;
  };

  const sideView = (side: m.Side) => (
    <Side
      key={side}
      label={NAMES[side]}
      tabs={st.sides[side].map((t) => ({
        id: t.id,
        ...labelOf(t),
      }))}
      open={st.open[side]}
      add={add}
      body={bodyOf(side)}
      onOpen={(id) => {
        apply((s) => m.select(s, id));
      }}
      onClose={(id) => {
        apply((s) => m.close(s, id));
      }}
      onAdd={(id) => {
        onAdd(side, id);
      }}
      onAction={(id, action: TabAction) => {
        apply((s) =>
          action === 'move'
            ? m.move(s, id, m.other(side), undefined)
            : action === 'swap'
              ? m.swap(s)
              : action === 'close'
                ? m.close(s, id)
                : m.closeOthers(s, id),
        );
      }}
      onDropTab={(id, before) => {
        apply((s) => m.move(s, id, side, before));
      }}
    />
  );

  return (
    <div className="flex h-full min-w-0 flex-col bg-(--ds-bg)">
      <TopBar
        homeHref={homeHref}
        path={path}
        settingsHref={settingsHref}
        edge="workspace"
      />
      <div ref={row} className="relative flex min-h-0 flex-1">
        {shown.map((side, i) => (
          <div
            key={side}
            className="flex min-w-0"
            style={
              both
                ? {
                    flex: `${String(side === 0 ? st.split : 1 - st.split)} 1 0`,
                    minWidth: SIDE_MIN,
                  }
                : { flex: '1 1 0' }
            }
          >
            {i === 1 && (
              <Divider
                onMove={move}
                onReset={() => {
                  apply((s) => m.setSplit(s, 0.5));
                }}
              />
            )}
            <div className="min-w-0 flex-1">{sideView(side)}</div>
          </div>
        ))}
        {dragged && folded !== undefined && !onlyTab(st, dragged) && (
          <SplitZones
            row={row}
            onDrop={(edge) => {
              apply((s) => m.splitOpen(s, dragged, edge));
              endDrag();
            }}
          />
        )}
      </div>
    </div>
  );
}
