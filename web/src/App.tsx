import { Agentation } from 'agentation';
import { lazy, Suspense } from 'react';
import { BrowserRouter, Outlet, Route, Routes } from 'react-router-dom';

import { useEventStream } from '@/api/events';
// Each feature registers what its events do to the cache on load.
import '@/api/library';
import '@/api/homework';
import '@/api/ask';
import '@/api/memory';
import { CourseScreen } from '@/screens/course';
import { HomeScreen } from '@/screens/home';
import { ListScreen } from '@/screens/list';
import { SettingsScreen } from '@/screens/settings';
import { WorkspaceScreen } from '@/screens/workspace';
import { Errors as ErrorCatalog } from '@/pages/errors';
import { Workspace } from '@/pages/workspace';

// The galleries are big (every component's section, every view's mock) and the
// product never opens them: they load when their route does, so the first
// paint of Home or a book doesn't parse them.
const Components = lazy(() =>
  import('@/pages/components').then((m) => ({ default: m.Components })),
);
const Views = lazy(() =>
  import('@/pages/views').then((m) => ({ default: m.Views })),
);

const Design = lazy(() =>
  import('@/pages/design').then((m) => ({ default: m.Design })),
);

/** The product's screens hold the live stream open. The gallery routes
 *  don't: a component or a view never talks to a real server. */
function Live() {
  useEventStream();
  return <Outlet />;
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        {/* The new backend's screens, which replace the old ones one by one
            (track 8): they need no old event bus. */}
        <Route path="/" element={<HomeScreen />} />
        <Route path="/courses" element={<ListScreen kind="courses" />} />
        <Route path="/courses/:id" element={<CourseScreen />} />
        <Route path="/courses/:id/work" element={<WorkspaceScreen />} />
        <Route path="/assignments" element={<ListScreen kind="work" />} />
        <Route path="/memories" element={<ListScreen kind="memories" />} />
        <Route path="/materials" element={<ListScreen kind="materials" />} />
        <Route path="/settings" element={<SettingsScreen />} />
        <Route element={<Live />}>
          <Route path="/books/:id" element={<Workspace />} />
          {/* Home's due list lands straight in a set's walkthrough. */}
          <Route path="/books/:id/homework/:homework" element={<Workspace />} />
        </Route>
        {/* Not in the nav: where you look at what a change did. */}
        <Route
          path="/components/:section?"
          element={
            <Suspense>
              <Components />
            </Suspense>
          }
        />
        <Route
          path="/views/:view?"
          element={
            <Suspense>
              <Views />
            </Suspense>
          }
        />
        <Route path="/errors/:section?" element={<ErrorCatalog />} />
        {/* The design system: one typed spec per unit, rendered. */}
        <Route
          path="/design/*"
          element={
            <Suspense>
              <Design />
            </Suspense>
          }
        />
      </Routes>
      {/* The agent feedback toolbar: development only, never in production. */}
      {import.meta.env.DEV && <Agentation endpoint="http://localhost:4747" />}
    </BrowserRouter>
  );
}
