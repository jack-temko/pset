import { describe, expect, it } from 'vitest';

import { innerHref } from './inner-href';

const click = (html: string, over: Partial<MouseEvent> = {}) => {
  const box = document.createElement('div');
  box.innerHTML = html;
  return {
    defaultPrevented: false,
    button: 0,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    target: box.querySelector('[data-t]'),
    ...over,
  };
};

describe('a click on a link', () => {
  it('goes through the router, whatever inside the link was pressed', () => {
    expect(
      innerHref(click('<a href="/courses/c1?x=1"><b data-t>x</b></a>')),
    ).toBe('/courses/c1?x=1');
  });
  it.each([
    ['a new tab', '<a data-t href="/x">x</a>', { ctrlKey: true }],
    ['the middle button', '<a data-t href="/x">x</a>', { button: 1 }],
    [
      'one already handled',
      '<a data-t href="/x">x</a>',
      { defaultPrevented: true },
    ],
    ['another site', '<a data-t href="https://example.com/x">x</a>', {}],
    ['a new window', '<a data-t target="_blank" href="/x">x</a>', {}],
    [
      'a file from the server',
      '<a data-t href="/api/sets/1/worksheet">x</a>',
      {},
    ],
    ['no link', '<b data-t>x</b>', {}],
  ])('leaves %s to the browser', (_, html, over) => {
    expect(innerHref(click(html, over))).toBeUndefined();
  });
});
