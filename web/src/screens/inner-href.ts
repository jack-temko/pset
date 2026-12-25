/**
 * The address a plain click on a link goes to inside the app, or `undefined`
 * when the browser should have it: a new tab, another site, a download, a
 * file the server sends (`/api/...`), or a click something else took.
 */
export function innerHref(e: {
  defaultPrevented: boolean;
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  target: EventTarget | null;
}): string | undefined {
  if (e.defaultPrevented || e.button !== 0) return undefined;
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return undefined;
  const a = e.target instanceof Element ? e.target.closest('a[href]') : null;
  if (!(a instanceof HTMLAnchorElement)) return undefined;
  if (a.target !== '' && a.target !== '_self') return undefined;
  if (a.hasAttribute('download')) return undefined;
  if (a.origin !== window.location.origin) return undefined;
  if (a.pathname.startsWith('/api/')) return undefined;
  return `${a.pathname}${a.search}${a.hash}`;
}
