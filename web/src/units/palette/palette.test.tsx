import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { Palette } from './index';
import { ITEMS } from './sample';
import { GROUP_CAP, search } from './search';

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const names = (typed: string) => search(ITEMS, typed).map((i) => i.label);

describe('what the palette finds', () => {
  it('starts with what the screen can do, not every material', () => {
    expect(names('')[0]).toBe('Mark done');
    expect(names('')).not.toContain('Problem set 4');
  });
  it('puts a name that starts with it before one that has it', () => {
    expect(names('4.6')).toEqual(['4.60', '4.61', '4.62']);
    const items = ['Set a problem', 'Problem'].map((label) => ({
      id: label,
      label,
      group: 'x',
    }));
    expect(search(items, 'pro').map((i) => i.label)[0]).toBe('Problem');
  });
  it('wants every word, in the name or the course beside it', () => {
    expect(names('set 5 circuits')).toEqual(['Problem set 5']);
    expect(names('set 5 signals')).toEqual([]);
    // A set's problems are found by its name too.
    expect(names('set 4 4.62')).toEqual(['4.62']);
  });
  it('ignores accents and capitals, and caps each group', () => {
    const many = Array.from({ length: 30 }, (_, i) => ({
      id: String(i),
      label: `Théorème ${String(i)}`,
      group: 'Materials',
    }));
    expect(search(many, 'THEOREME')).toHaveLength(GROUP_CAP);
  });
});

describe('Palette', () => {
  let root: Root;
  afterEach(() => {
    act(() => {
      root.unmount();
    });
    document.body.replaceChildren();
  });
  const open = () => {
    const el = document.createElement('div');
    document.body.append(el);
    root = createRoot(el);
    const pick = vi.fn();
    const close = vi.fn();
    act(() => {
      root.render(<Palette items={ITEMS} onPick={pick} onClose={close} />);
    });
    const press = (key: string) => {
      act(() => {
        document.activeElement?.dispatchEvent(
          new KeyboardEvent('keydown', { key, bubbles: true }),
        );
      });
    };
    return { el, pick, close, press };
  };
  it('moves with the arrows, round the ends, and picks with Enter', () => {
    const { press, pick } = open();
    press('ArrowDown');
    press('Enter');
    expect(pick).toHaveBeenLastCalledWith('j');
    press('ArrowUp');
    press('ArrowUp');
    press('Enter');
    expect(pick).toHaveBeenLastCalledWith('c2');
  });
  it('takes the cursor, and leaves on Escape', () => {
    const { el, press, close } = open();
    expect(document.activeElement).toBe(el.querySelector('input'));
    press('Escape');
    expect(close).toHaveBeenCalledOnce();
  });
});
