import { useEffect, type MouseEvent, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';

import '@/design/tokens.css';

import { innerHref } from './inner-href';
import { PaletteHost } from './palette';
import { UndoToastHost } from './undo';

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
      <PaletteHost>{children}</PaletteHost>
      <UndoToastHost />
    </div>
  );
}
