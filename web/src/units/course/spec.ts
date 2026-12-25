import { defineSpec } from '@/design/spec';

const ASSUMED = 'Assumed, to confirm with Jack';

export default defineSpec({
  id: 'course',
  kind: 'view',
  title: 'Course',
  group: 'Screens',
  purpose:
    'One course as a student checks on it: its name and where it stands, its Assignments and Materials, each with its own Add, then a stats box like Home’s.',
  exampleWidth: 'full',
  states: [
    {
      id: 'normal',
      name: 'One assignment to do',
      when: 'The usual course: a set to do, three materials, six finished sets one press away in Work’s header switch, "To do 1 · Done 6".',
      text: 'Done',
    },
    {
      id: 'nothing-due',
      name: 'Nothing due',
      when: 'Every set is finished: the line under the name is empty (its room kept), Work stays on To do saying "Nothing to do", and Done keeps its count.',
      text: 'Nothing to do',
    },
    {
      id: 'empty',
      name: 'Empty course',
      when: 'No work and no materials: both lists stay, each with its one-line message and its Add, and the stats box says no study time yet.',
      text: 'No study time yet',
    },
    {
      id: 'reading-in',
      name: 'A material reading in',
      when: 'A material is still being read in: its row shows the wait where the pages go.',
      text: 'Reading, about 2 min',
    },
    {
      id: 'review',
      name: 'A sheet to review',
      when: 'An assignment sheet was read: its lines over the list, each with a tick, and Add. Another is still being read.',
      text: 'Untick anything',
    },
    {
      id: 'trouble',
      name: 'Reading in, in trouble',
      when: 'There is no key, said once over the lists, and a sheet waits on it; and one PDF could not be opened, said in its own row.',
      text: 'no OpenRouter key',
    },
    {
      id: 'failed',
      name: 'Failed to load',
      when: 'The course could not be read: its quiet form, with an Error notice block under the name, Try again and Details.',
      text: "Couldn't load",
    },
  ],
  stress:
    'A 55 character name, 12 sets and 9 materials with 95 character names, 8 memories and 40 times the study: names wrap in the heading and truncate in rows.',
  flows: [
    { id: 'tonights-work', name: 'Open tonight’s work', steps: ['open-set'] },
    {
      id: 'add-work',
      name: 'Add an assignment sheet',
      steps: ['add-work', 'import-read'],
    },
    { id: 'add-material', name: 'Add a material', steps: ['add-material'] },
    {
      id: 'delete-and-undo',
      name: 'Delete an assignment, then undo',
      steps: ['row-menu', 'delete-set', 'undo'],
    },
    {
      id: 'delete-the-course',
      name: 'Delete the course',
      steps: ['course-menu', 'delete-course'],
    },
  ],
  actions: [
    {
      id: 'open-settings',
      label: 'Open Settings',
      does: 'Beside what readings wait on: goes to Settings, where it is fixed.',
    },
    {
      id: 'add-work',
      label: 'Add assignment',
      does: 'At the right of the heading: a menu, from an assignment sheet (the file picker) or typed by hand (a row for its name).',
    },
    {
      id: 'add-material',
      label: 'Add material',
      does: 'At the right of the Materials heading: opens the file picker; several files at once are fine, each shows as a new material reading in.',
    },
    {
      id: 'drop-files',
      label: 'Dropping files on the page',
      does: 'Adds them as Add material does.',
    },
    {
      id: 'open-set',
      label: 'An assignment’s name',
      does: 'Opens the assignment in the workspace. The workspace is not wired to this view yet, so it has no target.',
    },
    {
      id: 'open-material',
      label: 'A material’s name',
      does: 'Opens the workspace on that material alone. Not wired yet, so it has no target.',
    },
    {
      id: 'row-menu',
      label: 'A row’s ... menu',
      does: 'Opens the row’s menu: Open, Rename, Remove; for a material also Move to Textbooks or Materials and Upload a new version.',
      target: { unit: 'menu', state: 'more' },
    },
    {
      id: 'delete-set',
      label: 'Remove',
      does: 'The row goes at once; the toast says what went, with Undo.',
    },
    {
      id: 'remove-material',
      label: 'Remove',
      does: 'Removes the material and keeps the assignments made from it, with Undo.',
    },
    {
      id: 'undo',
      label: 'Undo',
      does: 'Puts back what was just deleted or removed.',
    },
    {
      id: 'course-menu',
      label: 'The heading’s ... menu',
      does: 'Opens Rename and Remove course.',
      target: { unit: 'menu', state: 'more' },
    },
    {
      id: 'delete-course',
      label: 'Remove course',
      does: 'Removes the course at once and goes Home, where the toast counts what went with it and has Undo.',
    },
    {
      id: 'import-read',
      label: 'Add 4 problems',
      does: 'Adds the ticked lines of a sheet that was read, as an assignment for each due date.',
    },
    {
      id: 'dismiss-read',
      label: 'Dismiss',
      does: 'Drops the sheet’s reading without adding anything.',
    },
    {
      id: 'forget-memory',
      label: 'Forget',
      does: 'Forgets one memory of the course, at once.',
    },
    {
      id: 'retry',
      label: 'Try again',
      does: 'Reads the course again.',
    },
  ],
  data: [
    {
      reads:
        'The course: its name, its assignments (due, problems done and total, time left), its materials (kind, pages, reading in), time studied, cost, memories',
      call: 'sample',
      before:
        'The name, from the link that was clicked. Nothing past it is drawn until the course is in (loading D2).',
    },
  ],
  inputs: [
    { name: 'memoryActions', does: 'What the memories’ rows and field do.' },
    { name: 'cantAdd', does: 'Why no material can be added now.' },
    {
      name: 'loading',
      does: 'Draws its quiet form: the top bar and the name, if known.',
    },
    {
      name: 'name',
      does: 'The course name from the clicked link, drawn while the course loads.',
    },
    {
      name: 'course',
      does: 'The course: name, assignments, materials, time, cost and memories.',
    },
    { name: 'failed', does: 'The read failed: shows the failed page.' },
    { name: 'today', does: 'The moment due dates count from.' },
    { name: 'unfolded', does: 'Opens every fold (the design page only).' },
    { name: 'workHref', does: 'Where Work\u2019s "Show all" goes.' },
    { name: 'materialsHref', does: 'Where Materials\u2019 "Show all" goes.' },
    {
      name: 'textbooksHref',
      does: 'Where Textbooks’ "Show all" goes; Materials’ when left out.',
    },
    { name: 'memoriesHref', does: "Where the memories' Show all goes." },
    {
      name: 'actions',
      does: 'What the page does to the course and its things.',
    },
    { name: 'onRetry', does: 'Reads the course again.' },
    { name: 'homeHref', does: 'Where the wordmark and "Home" go.' },
    { name: 'settingsHref', does: 'Where Settings goes.' },
  ],
  priority: {
    first: 'The name and where the course stands, then Work.',
    main: 'open-set',
  },
  sizes: {
    gives: [
      'Names wrap in the heading and truncate in rows',
      'The progress bar narrows before the due date does',
    ],
  },
  rules: {
    cite: [
      'quiet-when-repeated',
      'course-first',
      'work-first',
      'material-is-main',
      'one-primary',
      'honest-waits',
      'dates-only-given',
      'failure-says-what',
      'room-for-big-type',
      'figures-follow-text',
      'friction-matches-loss',
      'say-it-once',
      'sentence-case',
      'student-decides',
    ],
  },
  log: 'web/src/units/course/log.md',
  decisions: [
    {
      id: 'course-d34',
      decision:
        'Textbooks sit apart from Materials, over them, when there are any. A row’s menu moves one between the two.',
      why: 'The backend looks problems up in Textbooks first, so which side a book is on matters (ideas/backend-courses-grill.md).',
      beat: 'One list with the kind in each row',
      date: '2026-12-25',
    },
    {
      id: 'course-d35',
      decision:
        'Add assignment opens a menu of two: from a sheet, or typed by hand.',
      why: 'Not every course gives a PDF, and the page had only the file picker. The session’s call, for Jack to judge.',
      beat: 'The file picker alone; two buttons',
      date: '2026-12-25',
    },
    {
      id: 'course-d36',
      decision:
        'A sheet on its way in is a box over the list. Once read, it lists its lines with ticks and one Add; nothing is added before that.',
      why: 'The student decides what goes in, and the reading can be wrong. No unit had the review. The session’s call, for Jack to judge.',
      beat: 'Adding everything read, then editing; a screen of its own',
      date: '2026-12-25',
    },
    {
      id: 'course-d37',
      decision:
        'Removing the course, an assignment or a material is done at once and said in the toast with Undo. No dialog, and no Undo row.',
      why: 'Jack: "Undo, no confirms", courses included. Replaces the danger dialog (course-d24, d7) and the row (course-d17).',
      beat: 'Typing the course’s name to delete it',
      date: '2026-12-25',
    },
    {
      id: 'course-d38',
      decision:
        'What every reading waits on (the key) is said once, over the lists. What failed on its own is said in its row, with Try again in its menu.',
      why: 'A cause shared by every row would be said on each (say-it-once).',
      beat: 'The same sentence in every waiting row',
      date: '2026-12-25',
    },
    {
      id: 'course-d27',
      decision:
        '"Add work" and "Add material" sit at the right end of their headings, across from "Work" and "Materials", centred with them; nothing sits under the lists.',
      why: 'Jack: "Can we move these to be inline with the table headers, but across from them?" Supersedes where course-d20 put the Adds.',
      beat: 'An Add under each list',
      date: '2026-11-04',
    },
    {
      id: 'course-d26',
      decision:
        'The muted line under the name says only "Next due Thu" (or "Was due Oct 9"); with nothing dated it is empty and keeps its height, and Work says "Nothing to do".',
      why: 'Jack: "Line says only next due (Recommended)". "1 set to do" is the switch’s "To do 1" (say-it-once). Supersedes course-d19’s wording.',
      beat: '"1 set to do · next due Thu" and "Nothing due"',
      date: '2026-11-04',
    },
    {
      id: 'course-d25',
      decision:
        'Work’s Done fold is the list’s header switch, "To do 1 · Done 6". Work and Materials show 5 rows, then "Show all N"; Add stays under each (list-d3, d4).',
      why: 'Jack: "Switch in header (Recommended)", "Cap 5, Show all page (Recommended)", "Foot, with a count (Recommended)" (L1 to L3). Reverses C3.',
      beat: 'The Done fold; a separate Done list; expanding inline',
      date: '2026-11-04',
    },
    {
      id: 'course-d1',
      supersededBy: 'course-d15',
      decision:
        'The heading is the course name with one muted line under it ("1 set to do · next due Thu", or "Nothing due"), Add and a ... menu at the right (C1).',
      why: `${ASSUMED}: it answers "how is this course going" before any list.`,
      beat: 'A stats box like Home’s; the name alone',
      date: '2026-10-22',
    },
    {
      id: 'course-d2',
      decision:
        'The page is Home’s width (1012) and top bar, with the path "Home / ECE 210" (C2).',
      supersededBy: 'course-d28',
      why: `Confirmed by Jack: "same as home, we need to keep cross page uniformity where possible." one look across views.`,
      beat: 'A narrower page',
      date: '2026-10-22',
    },
    {
      id: 'course-d3',
      supersededBy: 'course-d25',
      decision:
        'Work is one list: sets to do by due date (undated last), the finished folded under "Done (6)" at its foot (C3).',
      why: `Confirmed by Jack: "One list, Done folded (Recommended)". one active set is the common case and old sets stay one click away.`,
      beat: 'Two lists; newest first with no fold',
      date: '2026-10-22',
    },
    {
      id: 'course-d4',
      decision:
        'A work row is Home’s assignment row without the course name: assignment, due tag, time left, due date, progress, then its ... menu (C4).',
      why: `Confirmed by Jack: "same as home, we need to keep cross page uniformity where possible." reuse; the course is the page.`,
      beat: 'A bigger card per set',
      date: '2026-10-22',
    },
    {
      id: 'course-d5',
      decision:
        'A material row is its name over "Textbook · 640 pages", and opens the workspace on it alone (C5).',
      why: `Confirmed by Jack: "Name, kind, pages (Recommended)". enough to tell two materials apart.`,
      beat: 'Name only; a cover thumbnail',
      date: '2026-10-22',
    },
    {
      id: 'course-d6',
      supersededBy: 'course-d20',
      decision:
        'One Add takes any file or several, and dropping files on the page does the same; PSet decides if each is work or a material (C6).',
      why: `${ASSUMED}: one door, no choosing first.`,
      beat: 'Add work and Add material; an Add per list',
      date: '2026-10-22',
    },
    {
      id: 'course-d7',
      decision:
        'The ... menu holds Rename and Delete course; deleting opens a dialog that counts what goes and asks for the course’s name (C7, G9).',
      why: `Confirmed by Jack: "In ... menus (Recommended)". rare actions stay out of sight.`,
      beat: 'Buttons on the page; in Settings',
      date: '2026-10-22',
    },
    {
      id: 'course-d8',
      decision:
        'A row’s ... menu: an assignment has Open, Rename and Delete with Undo; a material has Open, Rename and Remove, which keeps the assignments (C8).',
      why: `Confirmed by Jack: "In ... menus (Recommended)". the same Menu as the work pane.`,
      beat: 'Hover buttons on the row',
      date: '2026-10-22',
    },
    {
      id: 'course-d9',
      supersededBy: 'course-d21',
      decision:
        'A quiet "This course" footer: time studied (total and this week), cost so far, and "PSet remembers 8 things" unfolding a list with each removable (C9).',
      why: `${ASSUMED}: the memory screen's part and finding #5 asked for a cost total.`,
      beat: 'Memory in Settings; a stats box',
      date: '2026-10-22',
    },
    {
      id: 'course-d10',
      supersededBy: 'course-d22',
      decision:
        'An empty course is a centred "Nothing here yet", a line and Add; the heading’s Add and the lists wait until there is something (C10).',
      why: `${ASSUMED}: one clear next step, and one primary button.`,
      beat: 'Empty lists each with a hint',
      date: '2026-10-22',
    },
    {
      id: 'course-d11',
      decision:
        'A material still being read in shows "Reading, about 2 min" where its pages go (C11).',
      why: `Confirmed by Jack: "Row shows the wait (Recommended)". consistent with the material pane's wait.`,
      beat: 'Hiding it until ready',
      date: '2026-10-22',
    },
    {
      id: 'course-d12',
      decision:
        'No exam prep door: Work is problem sets only for now, and the idea is in ideas/on-hold.md (C12).',
      why: `${ASSUMED}: exam prep waits for its own design.`,
      beat: 'A third list, Exam prep',
      date: '2026-10-22',
    },
    {
      id: 'course-d13',
      decision:
        'The page loads as the Loaded standard asks: a skeleton shaped like each section, revealed together (C13).',
      why: `${ASSUMED}: nothing jumps on load.`,
      beat: 'A spinner',
      date: '2026-10-22',
      supersededBy: 'course-d32',
    },
    {
      id: 'course-d14',
      supersededBy: 'course-d17',
      decision:
        'The muted line under the heading also carries what just happened (Undo, files added), so no toast and no layout change.',
      why: 'Builder’s call, not in the grill: a toast would sit over the lists and one more place to look.',
      beat: 'A toast; a banner',
      date: '2026-10-22',
    },
    {
      id: 'course-d15',
      supersededBy: 'course-d19',
      decision:
        'The muted line under the heading is gone in every state: the Work list right below answers it, with its counter, and "Nothing due" is said once, in the list.',
      why: 'Assumed, to confirm with Jack (say-it-once): the line repeated the Work list and was untrue on an empty course. Supersedes C1’s line.',
      beat: '"1 set to do · next due Thu" under the name',
      date: '2026-10-22',
    },
    {
      id: 'course-d16',
      decision:
        'The path in the top bar and the heading stay: the path is navigation, the heading is the page’s identity.',
      why: 'Assumed, to confirm with Jack (say-it-once): the two say the name but do different jobs, one to go up and one to know where you are.',
      beat: 'Dropping the name from the path or the heading',
      date: '2026-10-22',
    },
    {
      id: 'course-d17',
      decision:
        'A deleted row becomes a one-line "Deleted … · Undo" row in place until the next action or 10 s. Added files show as new rows reading in.',
      why: 'Assumed, to confirm with Jack: supersedes the muted-line notice (course-d14); the change shows where it happened and nothing jumps.',
      beat: 'A notice in the heading’s muted line',
      date: '2026-10-22',
    },
    {
      id: 'course-d19',
      supersededBy: 'course-d26',
      decision:
        'Under the name sits the muted line, "1 set to do · next due Thu" or "Nothing due", then Home’s stats box. This puts back the line course-d15 removed.',
      why: 'Confirmed by Jack: "muted line + stats box" (C1). The Work list no longer says "Nothing due" itself, so it is said once (say-it-once).',
      beat: 'The name alone',
      date: '2026-10-30',
    },
    {
      id: 'course-d20',
      supersededBy: 'course-d27',
      decision:
        'No Add by the heading: Work has "Add work" at its foot and Materials "Add material". Dropping files on the page still adds them as materials.',
      why: 'Confirmed by Jack: "An Add on each list" (C6). The button words and the drop are assumed, not asked.',
      beat: 'One Add by the heading that decides what a file is',
      date: '2026-10-30',
    },
    {
      id: 'course-d21',
      decision:
        'The quiet footer is gone: time and cost live in the stats box. "PSet remembers 8 things" stays as a small fold at the foot.',
      why: 'Confirmed by Jack: "Stats box instead" (C9). That the memories stay as a fold at the foot is assumed, not asked.',
      beat: 'A quiet footer of time, cost and memories',
      date: '2026-10-30',
    },
    {
      id: 'course-d22',
      decision:
        'An empty course keeps its shape: Work and Materials each with a one-line message and its Add, and the stats box says "No study time yet" at the same height.',
      why: 'Confirmed by Jack: "Both empty lists, each with its Add" (C10). The stats box showing, not hidden, is Jack’s ask in the same answer.',
      beat: 'A centred invitation and one Add',
      date: '2026-10-30',
    },
    {
      id: 'course-d23',
      decision:
        'The stats box is Home’s own: the heatmap beside this week’s bars, then problems done and cost so far, each with a sparkline, built from Home’s parts.',
      why: 'Confirmed by Jack: "same as home, we need to keep cross page uniformity where possible." (C2, C4)',
      beat: 'A different box for the course',
      date: '2026-10-30',
    },
    {
      id: 'course-d24',
      decision:
        'Delete course is the third level of asking: the danger dialog. Deleting an assignment or removing a material stays the first: at once, with Undo.',
      why: 'Confirmed by Jack: "Three levels (Recommended)" (settings-view-grill G9); rule friction-matches-loss.',
      beat: 'A small confirm for deleting a course',
      date: '2026-10-30',
    },
    {
      id: 'course-d28',
      decision:
        'The path starts at the course: "PSet / ECE 210". The wordmark is Home on every page (top-bar-d1), so a Home crumb said it twice.',
      why: 'Fable review, item 9; it matches the workspace path. Jack took it in the review batch.',
      beat: 'A Home crumb after the wordmark (course-d2)',
      date: '2026-11-09',
    },
    {
      id: 'course-d29',
      decision:
        'The memories fold holds the Memory unit\'s list (whole text, the "..." menu, cap 5, Show all) and is hidden when there are none.',
      why: 'Fable review, items 13 and 15: one shape for a memory, and a zero says nothing. Jack took them in the review batch.',
      beat: 'Its own one-line rows with Forget, all shown; "PSet remembers 0 things"',
      date: '2026-11-09',
    },
    {
      id: 'course-d30',
      decision:
        'With one assignment to do, the line under the name stays empty (its height kept): the row already says the date twice.',
      why: 'Fable review, item 20: "Next due Thu", the Due soon tag and "Due Thu" said one date three times. Jack took it in the batch.',
      beat: '"Next due Thu" above a list of one',
      date: '2026-11-09',
    },
    {
      id: 'course-d31',
      decision:
        "Course reads name and line, Assignments, Materials, the stats box, memories. The box is still Home's own; Home keeps it first.",
      why: 'Jack: "Assignments first (Recommended)": the one active assignment was below the fold (ideas/fable-review-grill.md D1).',
      beat: "The stats box first (course-d23's order)",
      date: '2026-11-09',
    },
    {
      id: 'course-d32',
      decision:
        'Its quiet form is the top bar and the name the link carried, and nothing past it. A failed read keeps that and puts the Error notice under the name (A3).',
      why: 'Jack, 2026-11-16: "Hold the old screen" and "Stop at first unknown" (ideas/skeleton-grill.md D1, D2).',
      beat: 'A skeleton shaped like each section (course-d13)',
      date: '2026-11-16',
    },
    {
      id: 'course-d33',
      decision:
        'A set or material being read in says "Reading, about N min" in its row, shimmering: one look for PSet at work.',
      why: 'Jack, 2026-11-17, on the shimmer on Checking: "anywhere else that could use it?", then "build all as described".',
      beat: 'A spinner beside the text; plain text',
      date: '2026-11-16',
    },
  ],
});
