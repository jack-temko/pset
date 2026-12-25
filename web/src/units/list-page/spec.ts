import { defineSpec } from '@/design/spec';

const ASSUMED = 'Assumed, to confirm with Jack';

export default defineSpec({
  id: 'list-page',
  kind: 'view',
  title: 'List page',
  group: 'Screens',
  purpose:
    'The one page every list that passes five rows opens: a heading, a filter bar and the same list box holding every match, for a student looking for an old assignment or a thing PSet remembers.',
  exampleWidth: 'full',
  states: [
    {
      id: 'filtered',
      name: 'Pre-filtered from Show all',
      when: 'Opened from "Show all 6" under ECE 210’s Done: the course and state are already set, the path reads "ECE 210 / Assignments", and the rows carry no course name.',
      text: 'Finished',
    },
    {
      id: 'all-courses',
      name: 'Across courses',
      when: 'Opened from Home’s Assignments: every course, to do, soonest due first; each row names its course.',
      text: 'All courses',
    },
    {
      id: 'no-matches',
      name: 'No matches',
      when: 'A search matches nothing: one quiet line with Clear filters; the switch still shows where the counts are.',
      text: 'No assignments match',
    },
    {
      id: 'nothing-to-do',
      name: 'Nothing to do',
      when: 'Every assignment is done and the search is empty: the list stays on To do with its one quiet line, and Done keeps its count.',
      text: 'Nothing to do',
    },
    {
      id: 'many',
      name: 'Hundreds of assignments',
      when: 'Nearly three hundred finished assignments: every one in one scroll, no pages and no Load more.',
      text: 'Done',
    },
    {
      id: 'memories',
      name: 'Memories',
      when: 'The same page for what PSet remembers: the header switch reads "Yours 12 · From Ask 8", rows are the text and when it was added.',
      text: 'From Ask',
    },
    {
      id: 'courses',
      name: 'Courses',
      when: 'Opened from Home’s Courses: course rows, no switch, only search and Sort.',
      text: 'Thermodynamics',
    },
    {
      id: 'materials',
      name: 'Materials',
      when: 'Opened from a course’s Textbooks or Materials: the switch is those two, the rows and their menu are Course’s own.',
      text: 'Textbooks',
    },
    {
      id: 'failed',
      name: 'Failed to load',
      when: 'The list could not be read: the title and filter bar stay, with an Error notice and Try again.',
      text: 'Try again',
    },
  ],
  stress:
    'Nearly three hundred sets, 95 character names and a 55 character course: names truncate, the list scrolls and the filter bar holds one line.',
  flows: [
    {
      id: 'find-an-old-set',
      name: 'Find an old assignment',
      steps: ['search', 'open-set'],
    },
    {
      id: 'narrow-by-course',
      name: 'Narrow to one course',
      steps: ['pick-course', 'open-set'],
    },
    {
      id: 'start-over',
      name: 'Start over after no match',
      steps: ['search', 'clear-filters'],
    },
  ],
  actions: [
    { id: 'retry', label: 'Try again', does: 'Reads the list again.' },
    {
      id: 'search',
      label: 'Search assignments',
      does: 'Narrows the list to names that contain what is typed, as it is typed.',
    },
    {
      id: 'pick-course',
      label: 'Course',
      does: 'Opens a menu of All courses and each course; the button shows the current one, and the path gains the course.',
    },
    {
      id: 'pick-sort',
      label: 'Sort',
      does: 'Opens a menu of orders; the button shows the current one.',
    },
    {
      id: 'switch-state',
      label: 'To do, Done',
      does: 'The header switch: swaps the rows to that state, both counts always in view.',
    },
    {
      id: 'clear-filters',
      label: 'Clear filters',
      does: 'In the no-matches line, which a non-empty search that matches nothing shows: empties the search and assignments the course back to All courses.',
    },
    {
      id: 'open-set',
      label: 'An assignment’s name',
      does: 'Opens the assignment in the workspace. The workspace is not wired to this view yet, so it has no target.',
    },
  ],
  data: [
    {
      reads:
        'Every assignment (name, course, due, problems done and total, time left, when finished) or every memory (text, course, source, when added)',
      call: 'sample',
      before:
        'Which list and its filters, from the Show all that opened it. The list itself waits for the items (loading D2).',
    },
  ],
  inputs: [
    { name: 'memoryActions', does: 'What a memory’s row does.' },
    { name: 'actions', does: 'What a row’s menu does, as on Course.' },
    { name: 'failed', does: 'Why the list could not be read.' },
    { name: 'onRetry', does: 'Reads the list again.' },
    {
      name: 'loading',
      does: 'Draws its quiet form: the crumbs, the title and the filter bar.',
    },
    {
      name: 'kind',
      does: 'Which list (work, memories or courses), known from the Show all that opened it.',
    },
    {
      name: 'page',
      does: 'The kind of list (work, memories or courses) and every item in it.',
    },
    {
      name: 'initial',
      does: 'Where the filters start: what "Show all" came from.',
    },
    {
      name: 'courseHref',
      does: 'Where a course’s name goes: the path’s crumb and each row’s course. A placeholder until wired (A6).',
    },
    { name: 'today', does: 'The moment due dates count from.' },
    { name: 'homeHref', does: 'Where the wordmark and "Home" go.' },
    { name: 'settingsHref', does: 'Where Settings goes.' },
  ],
  priority: {
    first: 'The list: its switch with both counts, then the rows.',
    main: 'open-set',
  },
  sizes: {
    gives: [
      'Names truncate in rows',
      'The progress bar narrows before the due date does',
      'The search field narrows before the menus do',
    ],
  },
  rules: {
    cite: [
      'work-first',
      'honest-waits',
      'dates-only-given',
      'room-for-big-type',
      'one-primary',
      'say-it-once',
      'sentence-case',
      'student-decides',
    ],
  },
  log: 'web/src/units/list-page/log.md',
  decisions: [
    {
      id: 'list-page-d10',
      decision:
        'Materials have this page too, with Textbooks and Materials as its switch. Its rows, and an assignment’s, are Course’s own, menu and all.',
      why: 'Course’s Materials capped at five and "Show all" had nowhere to go. One row for a thing everywhere it is listed.',
      beat: 'A page of its own; expanding the list on Course',
      date: '2026-12-25',
    },
    {
      id: 'list-page-d1',
      decision:
        'One page template for any kind of item that passes the cap: path, heading, filter bar, the list box. Work and Memories use it now.',
      why: 'Jack: "Any that pass the cap (Recommended)" (L4): one page to learn.',
      beat: 'Work and Memories only; Work only',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d2',
      decision:
        'A search field that matches names and menus for Course and Sort, each showing its current value. The state is the header switch alone.',
      why: 'Jack: "Search field + menus (Recommended)" (L5): readable at a glance, nothing to learn.',
      beat: 'Typed filters ("is:done course:ECE210"); search only',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d3',
      decision:
        'One scroll holds every match: no pages. Filters start from Show all’s list; the sample keeps them in state, as the design page’s address is taken.',
      why: 'Jack: "One scroll, all rows (Recommended)" (L6). The address is A2 of the grill, assumed; the sample keeping state is a harness limit.',
      beat: 'Pages of 25; Load 50 more',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d4',
      decision:
        'A row is the summary’s own row (assignment, due tag, due date, progress bar), plus the course name on line two when the page spans courses.',
      why: 'Jack: "Same rows as summaries (Recommended)" (L10): cross-page uniformity.',
      beat: 'A table with sortable columns',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d5',
      decision:
        'Sort defaults: work by due date while to do and newest finished once done; memories newest first. Choosing a state puts the sort back to its default.',
      why: `${ASSUMED} (A5 of the grill).`,
      beat: 'One fixed order',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d6',
      decision:
        'The page is reached only from a list’s "Show all"; the top bar path ("ECE 210 / Assignments") leads back. It has no entry of its own.',
      why: 'Jack: "Only via Show all (Recommended)" (L7).',
      beat: 'Permanent Work and Memories entries in the top bar',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d7',
      decision:
        'The header switch is the only state control: no State menu in the filter bar (say-it-once). Memories use it too: "Yours 12 · From Ask 8".',
      why: 'Jack: "It becomes the header switch (Recommended)" (L11) and, after review, "Drop the State menu (Recommended)" (L12).',
      beat: 'A kind menu on the page only',
      date: '2026-11-04',
    },
    {
      id: 'list-page-d8',
      decision:
        'A finished row drops its progress bar: its status already says "Finished Oct 6", and a full bar on every Done row says nothing.',
      why: 'Fable review, item 18; say-it-once. Jack took it in the review batch.',
      beat: 'The summary row unchanged on Done (list-page-d4)',
      date: '2026-11-09',
    },
    {
      id: 'list-page-d9',
      decision:
        'Its quiet form is the crumbs, the title and the filter bar, all known from the Show all that opened it; it stops at the list, whose length is not.',
      why: 'Jack, 2026-11-16: "Hold the old screen" and "Stop at first unknown" (ideas/skeleton-grill.md D1, D2).',
      beat: 'A bar where the heading, the filter bar and six rows go',
      date: '2026-11-16',
    },
  ],
});
