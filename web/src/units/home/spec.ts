import { defineSpec } from '@/design/spec';

export default defineSpec({
  id: 'home',
  kind: 'view',
  title: 'Home',
  group: 'Screens',
  purpose:
    'The first screen: a greeting, a heatmap of 6 months of study with this week and its sparklines beside it, then the Assignments list and the Courses list.',
  states: [
    {
      id: 'first-run',
      name: 'No courses yet',
      when: 'The first visit: no name, no time, and two empty lists that say what goes in them; Add course is the one thing to do.',
      text: 'No courses yet',
    },
    {
      id: 'failed',
      name: 'Failed to load',
      when: 'The courses or assignments could not be read: its quiet form with an Error notice and Try again.',
      text: 'Try again',
    },
    {
      id: 'default',
      name: 'This week with sparklines',
      when: 'The one box: the heatmap left; right, this week as seven bars with last week muted, then problems done and what is left, a 14-day sparkline beside each.',
    },
    {
      id: 'no-time',
      name: 'No time yet, no name',
      when: 'A new student: no name, the empty grid under "No time studied yet", 0 m and 0 in the figures and nothing due.',
      text: 'No time studied yet',
    },
  ],
  stress:
    'A 40 character name, a 70 character set title and a set of 999 questions and figures of 99 h or more: long text wraps or truncates and nothing overflows.',
  flows: [
    {
      id: 'pick-tonights-work',
      name: 'Pick tonight\u2019s work',
      steps: ['open-set'],
    },
    {
      id: 'by-way-of-the-course',
      name: 'By way of the course',
      steps: ['open-course'],
    },
    {
      id: 'first-course',
      name: 'Start a course',
      steps: ['add-course'],
    },
    { id: 'see-every-set', name: 'See every assignment', steps: ['show-all'] },
  ],
  actions: [
    {
      id: 'add-course',
      label: 'Add course',
      does: 'At the right of the Courses heading: a row opens at the top of the list to type its name; Enter adds it and goes to it.',
    },
    { id: 'retry', label: 'Try again', does: 'Reads Home again.' },
    {
      id: 'open-set',
      label: 'An assignment in Assignments',
      does: 'Opens the assignment in the workspace. The workspace is not a unit yet, so it has no target.',
    },
    {
      id: 'open-course',
      label: 'A course\u2019s name',
      does: 'Opens the course. The course screen is not a unit yet, so it has no target.',
    },
    {
      id: 'show-all',
      label: 'Show all 6',
      does: 'The last row of a list that has more than five: opens the list page, filtered to that list.',
      target: { unit: 'list-page', state: 'filtered' },
    },
  ],
  data: [
    {
      reads:
        'The name, the assignments (with problems done and total), and per day: minutes by course, problems done, problems left',
      call: 'sample',
    },
  ],
  inputs: [
    {
      name: 'loading',
      does: 'Draws its quiet form: the top bar alone.',
    },
    { name: 'courses', does: 'The courses, for the Courses list.' },
    {
      name: 'name',
      does: 'The student’s name, empty for a new student.',
    },
    {
      name: 'now',
      does: 'The moment, for the greeting and the dates.',
    },
    {
      name: 'pick',
      does: 'Which of the hour’s greetings.',
    },
    {
      name: 'sets',
      does: 'The assignments for the greeting’s line and what is left.',
    },
    {
      name: 'study',
      does: 'Per-day study, with problems done and problems left.',
    },
    {
      name: 'workHref',
      does: 'Where the Assignments list\u2019s "Show all" goes.',
    },
    {
      name: 'coursesHref',
      does: 'Where the Courses list\u2019s "Show all" goes.',
    },
    { name: 'homeHref', does: 'Where the wordmark goes.' },
    { name: 'settingsHref', does: 'Where Settings goes.' },
    { name: 'onAddCourse', does: 'Adds a course by name.' },
    { name: 'failed', does: 'Why Home could not be read.' },
    { name: 'onRetry', does: 'Reads Home again.' },
  ],
  priority: {
    first: 'The greeting and what is due next, then the Assignments list.',
    main: 'open-set',
  },
  sizes: {
    gives: [
      'The heatmap shows fewer weeks, the oldest going first',
      'The lists give way as their rows do',
    ],
  },
  rules: {
    cite: [
      'work-first',
      'room-for-big-type',
      'figures-follow-text',
      'serif-to-read',
      'honest-waits',
      'sentence-case',
      'say-it-once',
    ],
  },
  log: 'web/src/units/home/log.md',
  decisions: [
    {
      id: 'home-d21',
      decision:
        'Add course sits at the right of the Courses heading; the name is typed in a new first row, and Enter adds it and opens the course.',
      why: 'The screens grill lists "Add a course" and no unit had it. It sits where Course puts its Adds (course-d27). The session’s call, for Jack to judge.',
      beat: 'A dialog; a name field always in view',
      date: '2026-12-25',
    },
    {
      id: 'home-d22',
      decision:
        'A Home that could not be read is its quiet form with an Error notice and Try again. A failed name, week or day read leaves only its own part out.',
      why: 'Course’s own answer (course-d32), so the two match; settles home-d17. The session’s call.',
      beat: 'An empty Home, which would read as nothing to do',
      date: '2026-12-25',
    },
    {
      id: 'home-d23',
      decision:
        'An assignment that is done or turned in leaves the Assignments list, however recently it was due or opened.',
      why: 'The list is what to do next; without this a finished one stays "overdue" for good. The session’s call.',
      beat: 'Listing every one due or opened in the week',
      date: '2026-12-25',
    },
    {
      id: 'home-d1',
      decision:
        'Home opens with an info area (greeting, heatmap, this week), then Assignments, then Courses.',
      why: 'Jack: "plus some info on top (e.g. github style heatmap for work, stat tile, big greeting)" (S14, home-info-grill).',
      beat: 'One list of courses (S13)',
      date: '2026-10-16',
    },
    {
      id: 'home-d2',
      decision:
        'The three open picks are states of this view: span (6 months or a year), tiles (two or one), layout (beside or stacked). Eight states hold every pairing.',
      why: 'Jack: "pick the two most reasonable options and A/B them once we start building"; tiles and layout were picked "A/B" (D2, D3, D9).',
      beat: 'Deciding in the grill',
      date: '2026-10-16',
      supersededBy: 'home-d6',
    },
    {
      id: 'home-d3',
      decision:
        'At phone width the tiles sit above the heatmap and the heatmap shows fewer weeks, ending today.',
      why: 'Assumed in home-info-grill.',
      beat: 'Scrolling the heatmap sideways',
      date: '2026-10-16',
      supersededBy: 'home-d13',
    },
    {
      id: 'home-d4',
      decision:
        "Home's content is at most 1012 wide (the page-width token), centred; the top bar stays full width.",
      why: 'Jack: "Can we pick a resonable max width for this screen? I want the content to be centered, and not take up the whole screen." 1012 is GitHub\'s page width.',
      beat: 'Content across the whole window',
      date: '2026-10-21',
    },
    {
      id: 'home-d5',
      decision: 'The heatmap shows 6 months; the year span is gone.',
      why: 'Jack, 2026-10-21: "Lets go with the 6 months."',
      beat: 'A year of weeks',
      date: '2026-10-21',
    },
    {
      id: 'home-d6',
      decision:
        'This week sits beside the heatmap, in two states to compare, A with meters and B with sparklines. The panel, courses and sparklines options are dropped.',
      supersededBy: 'home-d10',
      why: 'Jack, 2026-10-21: "Week is my favorite. Drop the rest. Can we find a way to include sparklines in that one too? A/B it for me."',
      beat: 'Four options; tiles and layout picks',
      date: '2026-10-21',
    },
    {
      id: 'home-d7',
      decision:
        'Show time this week (bars, heading), problems done with last week by now, and what is left in assignments due in 7 days. No month total, active days, course.',
      why: 'Jack, 2026-10-21: "the most important ones to display and most useful." What is left is what a student can act on tonight.',
      beat: 'Most time this week, time this month, active days, sets finished',
      date: '2026-10-21',
    },
    {
      id: 'home-d8',
      decision:
        'The info area\u2019s box has no fill: an outline only, with the border and radius of the lists below.',
      why: 'Jack, 2026-10-21: "Make the backgrounds of the panels just outlines like the lists below them".',
      beat: 'A raised fill inside the border',
      date: '2026-10-21',
    },
    {
      id: 'home-d9',
      decision:
        'The info area is one outlined box with no fill: the heatmap left, this week right, a hairline between, 20px on every side. Nothing inside has its own outline.',
      why: 'Jack: "Go back to having all the stat stuff in one box", then "heatmap in box too please".',
      beat: 'A box round the stats only; a box round the heatmap',
      date: '2026-10-21',
    },
    {
      id: 'home-d10',
      decision:
        'Home has one info layout: this week with a sparkline beside each figure. State A, the meters, and everything only it used are gone.',
      why: 'Jack: "Lets go with spark lines, drop the other one, and anything else not used anymore."',
      beat: 'A, with meters; the tiles, layout and span picks',
      date: '2026-10-21',
    },
    {
      id: 'home-d11',
      decision:
        'Changes compare like with like: this week so far against last week up to the same weekday (by this time last week). Hidden when it is 0.',
      why: 'Coordinator, 2026-10-21: a Tuesday against a whole week would read "down" every Monday to Thursday. The days hold no hours, so today counts whole.',
      beat: 'This week so far against all of last week',
      date: '2026-10-21',
    },
    {
      id: 'home-d12',
      decision:
        'A change is muted: arrow and percent in the muted colour, never yellow or red. The Problems left sparkline is problems left per day over 14 days.',
      why: 'Coordinator, 2026-10-21: being behind on a Tuesday is not a warning; sets finished per day read as a flat line beside the figure and said nothing.',
      beat: 'Green and amber changes; sets finished per day',
      date: '2026-10-21',
    },
    {
      id: 'home-d13',
      decision:
        'Home has no narrow layout: this week is always beside the heatmap, and the heatmap alone gives way by showing fewer weeks.',
      why: 'Desktop only; the spec format change strips the narrow code (ideas/spec-format-grill.md, F10).',
      beat: 'Stacking the tiles above the heatmap at phone width (home-d3)',
      date: '2026-10-22',
    },
    {
      id: 'home-d14',
      decision:
        'The greeting\u2019s due line stays, though the first Assignments row shows the same date (say-it-once).',
      why: 'Jack, 2026-10-22: you know when the next one is due without reading Assignments.',
      beat: 'Dropping the repeat from the greeting',
      date: '2026-10-22',
    },
    {
      id: 'home-d15',
      decision:
        'Time this week shows in the info area and again on each course row (say-it-once).',
      why: 'Jack, 2026-10-22: the two are never on screen together, so nothing is said twice at once.',
      beat: 'Dropping the time from the course rows',
      date: '2026-10-22',
    },
    {
      id: 'home-d16',
      decision:
        'A row keeps the due tag beside the assignment name and the due date at the right (say-it-once).',
      why: 'Assumed, not asked: the tag gives urgency at a glance and the date gives the exact day.',
      beat: 'The tag in place of the date (set-line-d7)',
      date: '2026-10-22',
    },
    {
      id: 'home-d17',
      decision:
        'Home has no failed state yet: it reads sample data, and how a failed read looks is not designed.',
      why: 'Not designed: noted when the spec format dropped the data waiting and failed fields (ideas/spec-format-grill.md, F9).',
      beat: 'A failed line in the data section',
      date: '2026-10-22',
    },
    {
      id: 'home-d18',
      decision:
        'Assignments and Courses show five rows, then "Show all N" inside the box, linking to the list page; the heading has no link.',
      why: 'Jack, in ideas/list-pattern-grill.md: "Cap 5, Show all page (Recommended)" and "Foot, with a count (Recommended)" (L2, L3).',
      beat: '"Show all" at the heading’s right, going nowhere',
      date: '2026-11-04',
    },
    {
      id: 'home-d19',
      decision:
        'Loading, every part draws its own loading form at the shape (list counts, figure digits); headings, labels and links are real. HomeSkeleton is gone.',
      why: 'Step 7 of the loading skeleton plan (ideas/skeleton-plan.md): Home loads as itself, so nothing on it moves when its data comes.',
      beat: 'HomeSkeleton, a heading bar over a 346px slab per list',
      date: '2026-11-14',
      supersededBy: 'home-d20',
    },
    {
      id: 'home-d20',
      decision:
        'Its quiet form, past the grace, is the top bar alone: the greeting is data, so nothing below it is known (loading D2, A2).',
      why: 'Jack, 2026-11-16: "Hold the old screen" and "Only what has a caller" (ideas/skeleton-grill.md D1, D7): reads take 1 to 40 ms.',
      beat: 'Every part at the remembered shape (home-d19)',
      date: '2026-11-16',
    },
  ],
});
