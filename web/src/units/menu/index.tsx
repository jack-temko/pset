import { Ellipsis } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';

import { buttonLook } from '@/units/button/looks';
import type { ButtonVariant } from '@/units/button';

export interface MenuItem<Id extends string = string> {
  id: Id;
  label: string;
  /** Marks an item that takes something away. */
  danger?: boolean;
}

export interface MenuGroup {
  /** A small heading over the group; without it the group has none. */
  label?: string;
  items: readonly MenuItem[];
}

const EDGE = 8;

/** The trigger whose menu is open: one that says so, or a wrapper marked
 *  `data-menu-trigger="open"` round a button that can't. */
const OWN_TRIGGER =
  '[data-menu-trigger][aria-expanded="true"], [data-menu-trigger="open"]';

/** A small list of choices opened at a point (menu-d1). It is drawn in the
 *  browser's top layer, so no row of tabs clips it, and it keeps 8 from the
 *  window. Outside press, Escape or a pick closes it. A press on an element
 *  marked `data-menu-trigger` is left to that element, so its own click can
 *  toggle the menu. */
export function Menu({
  at,
  groups,
  label,
  onPick,
  onClose,
}: {
  /** The top left corner, in window coordinates. */
  at: { x: number; y: number };
  groups: readonly MenuGroup[];
  /** The menu's name. */
  label: string;
  onPick: (id: string) => void;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState(at);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (typeof el.showPopover === 'function' && !el.matches(':popover-open'))
      el.showPopover();
    const r = el.getBoundingClientRect();
    const vw = document.documentElement.clientWidth;
    const vh = document.documentElement.clientHeight;
    setPos({
      x: Math.max(EDGE, Math.min(at.x, vw - r.width - EDGE)),
      y: Math.max(EDGE, Math.min(at.y, vh - r.height - EDGE)),
    });
  }, [at.x, at.y]);

  useEffect(() => {
    const before = document.activeElement;
    ref.current?.querySelector<HTMLElement>('button')?.focus();
    const away = (e: PointerEvent) => {
      const t = e.target as Element | null;
      // Its own trigger's click toggles it. Another's opens another menu, and
      // this one gives way: one menu at a time.
      if (t?.closest(OWN_TRIGGER)) return;
      if (!ref.current?.contains(t)) onClose();
    };
    document.addEventListener('pointerdown', away, true);
    return () => {
      document.removeEventListener('pointerdown', away, true);
      if (
        before instanceof HTMLElement &&
        document.activeElement === document.body
      )
        before.focus();
    };
  }, [onClose]);

  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.stopPropagation();
      onClose();
      return;
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const all = [...(ref.current?.querySelectorAll('button') ?? [])];
    const i = all.indexOf(document.activeElement as HTMLButtonElement);
    const n = all.length;
    all[(i + (e.key === 'ArrowDown' ? 1 : n - 1)) % n]?.focus();
  };

  return (
    <div
      ref={ref}
      role="menu"
      aria-label={label}
      popover="manual"
      onKeyDown={onKey}
      style={{
        width: MENU_WIDTH,
        left: pos.x,
        top: pos.y,
        right: 'auto',
        bottom: 'auto',
        margin: 0,
      }}
      className="fixed max-h-[70vh] max-w-[calc(100vw-16px)] overflow-y-auto rounded-(--ds-radius-control) border border-(--ds-border) bg-(--ds-bg-raised) py-1 text-(--ds-fg)"
    >
      {groups.map((g, gi) => (
        <div
          key={g.label ?? String(gi)}
          className={
            gi > 0 ? 'mt-1 border-t border-(--ds-border-muted) pt-1' : ''
          }
        >
          {g.label && (
            <p className="ds-label px-3 py-1 text-(--ds-fg-muted)">{g.label}</p>
          )}
          {g.items.map((item) => (
            <button
              key={item.id}
              type="button"
              role="menuitem"
              title={item.label}
              onClick={() => {
                onPick(item.id);
              }}
              className={`ds-body flex h-8 w-full focus-visible:outline-offset-[-2px] items-center px-3 text-left hover:bg-(--ds-hover) active:bg-(--ds-pressed) ${item.danger ? 'text-(--ds-danger)' : ''}`}
            >
              <span className="min-w-0 truncate">{item.label}</span>
            </button>
          ))}
        </div>
      ))}
    </div>
  );
}

/** A "⋯" button that opens a short list of actions under it, right-aligned to
 *  it (menu-d2). The list is a `Menu`; pressing the button again closes it. */
export function MoreMenu<Id extends string>({
  label,
  items,
  onSelect,
  forceOpen,
  variant = 'quiet',
}: {
  /** The button's name: "More for this problem". */
  label: string;
  items: readonly MenuItem<Id>[];
  onSelect?: (id: Id) => void;
  /** Opens it from outside (the design page only). */
  forceOpen?: boolean;
  /** Quiet by default: a menu repeated on every row, or beside a heading, has
   *  no outline (quiet-when-repeated). */
  variant?: ButtonVariant;
}) {
  const [button, setButton] = useState<HTMLButtonElement | null>(null);
  const [shown, setShown] = useState(Boolean(forceOpen));
  const r = shown ? button?.getBoundingClientRect() : undefined;
  const at = r && { x: r.right - MENU_WIDTH, y: r.bottom + 4 };
  const close = () => {
    setShown(false);
  };
  return (
    <>
      <button
        ref={setButton}
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={at !== undefined}
        data-menu-trigger
        onClick={() => {
          setShown((v) => !v);
        }}
        className={`inline-flex h-(--ds-control) w-(--ds-control) shrink-0 items-center justify-center rounded-(--ds-radius-control) border ${buttonLook(variant)}`}
      >
        <Ellipsis className="size-4" aria-hidden />
      </button>
      {at && (
        <Menu
          at={at}
          label={label}
          groups={[{ items }]}
          onPick={(id) => {
            close();
            onSelect?.(id as Id);
          }}
          onClose={close}
        />
      )}
    </>
  );
}

/** The card's width, set inline: MoreMenu right-aligns by it, and the spacing
 *  scale has no 60, so a `w-60` class compiled to nothing and the card shrank
 *  to its text, far from the button. */
export const MENU_WIDTH = 240;
