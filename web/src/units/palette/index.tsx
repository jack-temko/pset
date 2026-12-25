import { useEffect, useId, useRef, useState } from 'react';

import { capsOf } from '@/lib/shortcuts';

import { search, type PaletteItem } from './search';

/** A shortcut as its keys. */
function Caps({ shortcut }: { shortcut: string }) {
  return (
    <span className="flex shrink-0 gap-1">
      {capsOf(shortcut).map((c, i) => (
        <kbd
          key={i}
          className="ds-small flex h-5 min-w-5 items-center justify-center rounded-(--ds-radius-segment) border border-(--ds-border) px-1 font-(family-name:--ds-font-sans) text-(--ds-fg-muted)"
        >
          {c}
        </kbd>
      ))}
    </span>
  );
}

/**
 * Ctrl+K: everything the student can do here, and every course, assignment,
 * problem and material by name (C1, C3). Type to narrow it, the arrows to
 * move, Enter to pick. Each action shows its key, so the palette is where
 * the keys are learned.
 */
export function Palette({
  items,
  startQuery = '',
  floating = true,
  onPick,
  onClose,
}: {
  items: readonly PaletteItem[];
  /** What is typed as it opens (the design page). */
  startQuery?: string;
  /** Over the page; false on the design page. */
  floating?: boolean;
  onPick: (id: string) => void;
  /** Escape, or a press outside. */
  onClose: () => void;
}) {
  const [query, setQuery] = useState(startQuery);
  const [at, setAt] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const id = useId();
  const shown = search(items, query);
  const here = Math.min(at, shown.length - 1);

  // The page's own focus comes back when the palette goes.
  useEffect(() => {
    if (!floating) return undefined;
    const before = document.activeElement;
    input.current?.focus();
    return () => {
      if (before instanceof HTMLElement && before.isConnected) before.focus();
    };
  }, [floating]);
  useEffect(() => {
    const row = list.current?.querySelector('[aria-selected="true"]');
    // jsdom has no scrolling at all.
    if (row && 'scrollIntoView' in row)
      row.scrollIntoView({ block: 'nearest' });
  }, [here, query]);

  const box = (
    <div
      role="dialog"
      aria-label="Do or go to"
      aria-modal={floating}
      className="flex max-h-[min(480px,70vh)] w-[600px] max-w-full flex-col overflow-hidden rounded-(--ds-radius-control) border border-(--ds-border) bg-(--ds-bg-raised) shadow-lg"
      onKeyDown={(e) => {
        const by =
          e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : undefined;
        if (by !== undefined && shown.length > 0) {
          e.preventDefault();
          setAt((here + by + shown.length) % shown.length);
        } else if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
          e.preventDefault();
          const pick = shown.at(here);
          if (pick && here >= 0) onPick(pick.id);
        } else if (e.key === 'Escape') {
          e.preventDefault();
          e.stopPropagation();
          onClose();
        } else if (e.key === 'Tab') {
          // There is one field: Tab has nowhere to go but out.
          e.preventDefault();
        }
      }}
    >
      <input
        ref={input}
        role="combobox"
        aria-label="Do or go to"
        aria-expanded
        aria-controls={id}
        aria-activedescendant={here >= 0 ? `${id}-${String(here)}` : undefined}
        value={query}
        placeholder="What to do, or where to go"
        spellCheck={false}
        autoComplete="off"
        onChange={(e) => {
          setQuery(e.target.value);
          setAt(0);
        }}
        className="ds-body h-12 shrink-0 border-b border-(--ds-border) bg-transparent px-4 text-(--ds-fg) outline-none placeholder:text-(--ds-fg-muted)"
      />
      <div
        ref={list}
        id={id}
        role="listbox"
        className="min-h-0 overflow-auto p-2"
      >
        {shown.length === 0 && (
          <p className="ds-body px-2 py-3 text-(--ds-fg-muted)">
            Nothing here is called that
          </p>
        )}
        {shown.map((item, i) => (
          <div key={item.id}>
            {item.group !== shown.at(i - 1)?.group || i === 0 ? (
              <p className="ds-small px-2 pt-2 pb-1 text-(--ds-fg-muted)">
                {item.group}
              </p>
            ) : null}
            <div
              id={`${id}-${String(i)}`}
              role="option"
              aria-selected={i === here}
              onPointerMove={() => {
                setAt(i);
              }}
              onClick={() => {
                onPick(item.id);
              }}
              className={`flex min-h-8 cursor-pointer items-center gap-3 rounded-(--ds-radius-control) px-2 py-1 ${i === here ? 'bg-(--ds-hover)' : ''}`}
            >
              <span className="min-w-0 flex-1">
                <span
                  className={`ds-body block truncate ${item.blocked === undefined ? 'text-(--ds-fg)' : 'text-(--ds-fg-muted)'}`}
                >
                  {item.label}
                  {item.note !== undefined && (
                    <span className="text-(--ds-fg-muted)">{` · ${item.note}`}</span>
                  )}
                </span>
                {item.blocked !== undefined && (
                  <span className="ds-small block text-(--ds-fg-muted) [overflow-wrap:anywhere]">
                    {item.blocked}
                  </span>
                )}
              </span>
              {item.shortcut !== undefined && <Caps shortcut={item.shortcut} />}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
  if (!floating) return box;
  return (
    <div
      className="fixed inset-0 z-50 flex justify-center bg-(--ds-bg-inset)/60 px-4 pt-[12vh]"
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="max-w-full">{box}</div>
    </div>
  );
}
