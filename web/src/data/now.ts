import { useEffect, useState } from 'react';

/** The moment, moving on each minute and when the tab is shown again, so
 *  "Due today" and the greeting don't stay on yesterday's in a tab left
 *  open overnight. */
export function useNow(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const tick = () => {
      setNow(new Date());
    };
    const t = setInterval(tick, 60_000);
    document.addEventListener('visibilitychange', tick);
    return () => {
      clearInterval(t);
      document.removeEventListener('visibilitychange', tick);
    };
  }, []);
  return now;
}
