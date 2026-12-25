import { useEffect, type MouseEvent, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';

import '@/design/tokens.css';

import { UndoToastHost } from './undo';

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

/**
 * The page around every screen of the new design: the foundations' one
 * theme (`ds`, ideas/theme.md), filling the window. The old app's tokens
 * and theme stay with the old pages until the cut-over. It holds the one
 * undo toast, names the browser's tab, and is where links meet the router:
 * the units draw plain anchors and know no router, so one listener here
 * turns a plain click into a navigation, which keeps the store.
 */
export function Frame({
  title,
  children,
}: {
  /** What the browser's tab says before "PSet". */
  title?: string;
  children: ReactNode;
}) {
  const navigate = useNavigate();
  useEffect(() => {
    document.title =
      title === undefined || title === '' ? 'PSet' : `${title} · PSet`;
  }, [title]);
  return (
    // The listener only reads clicks that bubble from real links, which the
    // keyboard makes too: the div itself is no control.
    <div
      className="ds min-h-screen bg-(--ds-bg) text-(--ds-fg)"
      onClick={(e: MouseEvent) => {
        const to = innerHref(e);
        if (to === undefined) return;
        e.preventDefault();
        void navigate(to);
      }}
    >
      {children}
      <UndoToastHost />
    </div>
  );
}
