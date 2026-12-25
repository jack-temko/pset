import { useEffect, useRef } from 'react';

import { api } from '@/api/client';
import type { Kind, Stretch } from '@/api/gen/study';

/** How often the stretch in progress is sent. */
export const SEND_MS = 30_000;
/** How long without a press, a key or a scroll before the student has gone:
 *  long on a problem, which is worked on paper, shorter while reading. */
export const IDLE_MS: Record<Kind, number> = {
  homework: 20 * 60_000,
  reading: 5 * 60_000,
  asking: 5 * 60_000,
};
/** A stretch that ends for want of a sign ends this long after the last. */
export const GRACE_MS = 60_000;

/** What the student is doing now: nothing, when no tab says. */
export interface Doing {
  kind: Kind;
  questionId?: string;
}

/**
 * Counts study time in a course as stretches, while the page is visible and
 * the student is there. `doing` is asked each second, so a stretch ends and
 * another starts as they move from a problem to the book. The one going is
 * sent every half-minute and as it ends, under one id: the server only moves
 * its end on, so a send lost or sent twice costs nothing.
 *
 * A failed send is not said: time is no work of the student's to lose, and
 * the next send carries it all.
 */
export function useStudyTime(
  courseId: string,
  doing: () => Doing | undefined,
): void {
  const latest = useRef(doing);
  useEffect(() => {
    latest.current = doing;
  });
  useEffect(() => {
    let last = Date.now();
    let sent = 0;
    let open: { id: string; started: number; doing: Doing } | undefined;
    const send = (now: number, keepalive = false) => {
      if (open === undefined) return;
      const ended = Math.max(open.started, Math.min(now, last + GRACE_MS));
      sent = now;
      if (ended === open.started) return;
      const { kind, questionId } = open.doing;
      const body: Stretch = {
        id: open.id,
        courseId,
        kind,
        started: new Date(open.started).toISOString(),
        ended: new Date(ended).toISOString(),
        ...(questionId === undefined ? {} : { questionId }),
      };
      api('POST', '/api/time', body, { keepalive }).catch(() => undefined);
    };
    const end = (now: number, keepalive = false) => {
      send(now, keepalive);
      open = undefined;
    };
    const tick = () => {
      const now = Date.now();
      const d = latest.current();
      if (
        d === undefined ||
        document.visibilityState !== 'visible' ||
        now - last > IDLE_MS[d.kind]
      ) {
        end(now);
        return;
      }
      if (
        open !== undefined &&
        (open.doing.kind !== d.kind || open.doing.questionId !== d.questionId)
      ) {
        end(now);
      }
      if (open === undefined) {
        open = { id: crypto.randomUUID(), started: now, doing: d };
        sent = now;
      } else if (now - sent >= SEND_MS) {
        send(now);
      }
    };
    const touch = () => {
      last = Date.now();
    };
    // Leaving is the student's own act: they were there until now.
    const leave = () => {
      touch();
      end(Date.now(), true);
    };
    const onVisible = () => {
      if (document.visibilityState === 'visible') touch();
      else leave();
    };
    const signs = ['pointerdown', 'keydown', 'wheel', 'scroll'] as const;
    for (const s of signs) {
      window.addEventListener(s, touch, { passive: true, capture: true });
    }
    document.addEventListener('visibilitychange', onVisible);
    window.addEventListener('pagehide', leave);
    const timer = setInterval(tick, 1000);
    tick();
    return () => {
      clearInterval(timer);
      leave();
      for (const s of signs) {
        window.removeEventListener(s, touch, { capture: true });
      }
      document.removeEventListener('visibilitychange', onVisible);
      window.removeEventListener('pagehide', leave);
    };
  }, [courseId]);
}
