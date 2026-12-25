import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, expect, it, vi } from 'vitest';

import { SAMPLE_ACTIONS } from './actions';
import { MemoryArea } from './index';

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

describe('adding a memory', () => {
  const open = (took: boolean) => {
    const el = document.createElement('div');
    document.body.append(el);
    const root = createRoot(el);
    const add = vi.fn(() => Promise.resolve(took));
    act(() => {
      root.render(
        <MemoryArea
          memories={[]}
          actions={{ ...SAMPLE_ACTIONS, add }}
          showAllHref="#"
        />,
      );
    });
    const field = () => el.querySelector('textarea') as HTMLTextAreaElement;
    const type = (text: string) => {
      act(() => {
        Object.getOwnPropertyDescriptor(
          HTMLTextAreaElement.prototype,
          'value',
        )?.set?.call(field(), text);
        field().dispatchEvent(new Event('input', { bubbles: true }));
      });
    };
    const press = () =>
      act(async () => {
        // As a real press does: the field loses the cursor, then the click.
        field().focus();
        field().blur();
        [...el.querySelectorAll('button')]
          .find((b) => b.textContent === 'Add')
          ?.click();
        await Promise.resolve();
      });
    return { add, field, type, press };
  };

  it('adds once, though the field and the button both send it', async () => {
    const { add, field, type, press } = open(true);
    type('No PSpice');
    await press();
    expect(add).toHaveBeenCalledOnce();
    expect(field().value).toBe('');
  });

  it('keeps what was typed when it is refused', async () => {
    const { field, type, press } = open(false);
    type('No PSpice');
    await press();
    expect(field().value).toBe('No PSpice');
  });
});
