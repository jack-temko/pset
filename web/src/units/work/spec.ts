import { defineSpec } from '@/design/spec';

export default defineSpec({
  id: 'work',
  kind: 'pane',
  title: 'Work',
  group: 'Work',
  purpose:
    'One problem set being worked: the assignment line, a strip of every problem, the one you are on with its help, and a summary as the last stop.',
  states: [
    {
      id: 'current-underline',
      name: 'In progress, current underlined',
      when: 'Eight problems, one in each state, the current one marked by a line under its segment; the fourth problem with its note and parts.',
    },
    {
      id: 'summary',
      name: 'Summary, not finished',
      when: 'The "Summary" label after the bar was pressed with 2 of 8 done: "2 of 8 done", total time, time per problem, Turn in.',
      text: '2 of 8 done',
    },
    {
      id: 'summary-finished',
      name: 'Summary, finished',
      when: 'All done: "All 8 done", one muted line of figures, the bars, the longest, Turn in and Back to the course.',
      text: 'All 8 done',
    },
    {
      id: 'summary-turned-in',
      name: 'Summary, turned in',
      when: 'Handed in: "Turned in Oct 14", the same figures, and Take back where Turn in was.',
      text: 'Turned in Oct 14',
    },
    {
      id: 'empty',
      name: 'No problems yet',
      when: 'A set with no problems: "No problems yet" and Add problems, centred in the pane.',
      text: 'No problems yet',
    },
    {
      id: 'plain',
      name: 'Plain problem',
      when: 'A one line statement, no note, no figures, help closed: the plainest a problem gets.',
    },
    {
      id: 'finding',
      name: 'A problem still being found',
      when: 'The fifth problem is being found: its place and the wait, a dashed chip, and the rest of the assignment works.',
      text: 'Finding 4.62 on p. 112 · about 10 s',
    },
    {
      id: 'failed',
      name: 'A problem not found',
      when: 'The fifth problem could not be found: what failed, what was tried, and the fix to try next.',
      text: "Couldn't find 4.62",
    },
  ],
  exampleWidth: 640,
  stress:
    '30 problems in the strip, 60 character labels, a 90 character set name, and a first problem with a long statement, a long note and a 70 character word.',
  flows: [
    {
      id: 'work-the-set',
      name: 'Work the assignment to the end',
      steps: [
        'open-set',
        'read-hint',
        'mark-done',
        'next',
        'jump',
        'finish',
        'turn-in',
      ],
    },
  ],
  actions: [
    {
      id: 'open-set',
      label: 'An assignment in Assignments',
      does: 'Opens the assignment at the problem the student left, or the first one to do.',
      target: { unit: 'work', state: 'current-underline' },
    },
    {
      id: 'read-hint',
      label: 'Hint',
      does: 'Opens the hint under the problem; the walkthrough and answer stay closed until asked.',
    },
    {
      id: 'mark-done',
      label: 'Mark done',
      does: 'Marks the problem done. It does not move on.',
    },
    {
      id: 'next',
      label: 'Next',
      does: 'Goes to the next problem still to do, past the end back to the start. It marks nothing.',
    },
    {
      id: 'jump',
      label: 'A chip in the strip',
      does: 'Goes to that problem in one click, such as the fifth.',
    },
    {
      id: 'finish',
      label: 'Mark done on the last problem',
      does: 'Shows the summary, with every problem done.',
      target: { unit: 'work', state: 'summary-finished' },
    },
    {
      id: 'open-summary',
      label: 'The "Summary" label after the bar',
      does: 'Opens the summary any time. A segment returns to its problem; Next on the last problem comes here too.',
      target: { unit: 'work', state: 'summary' },
    },
    {
      id: 'turn-in',
      label: 'Turn in',
      does: 'Hands the assignment in; with problems left it asks first.',
      target: { unit: 'work', state: 'summary-turned-in' },
    },
    {
      id: 'take-back',
      label: 'Take back',
      does: 'Takes the assignment back so it can be worked on again.',
    },
    {
      id: 'open-page',
      label: 'The page link',
      does: 'Tells the workspace to turn the material to the page and outline the problem’s box. The workspace is not a unit yet, so it has no target.',
    },
    {
      id: 'ask',
      label: 'Ask about this',
      does: 'Tells the workspace to open Ask with "About 4.62" as a chip. It has no target yet.',
    },
    {
      id: 'remove',
      label: 'Remove, in the problem menu',
      does: 'Removes the problem at once; the toast says so, with Undo.',
    },
    {
      id: 'set-menu',
      label: 'The assignment menu',
      does: 'Add problems, Add one by boxing it on the page, Edit, Print worksheet, Turn in or Take back, Remove (with Undo).',
    },
    {
      id: 'add-problems',
      label: 'Add problems',
      does: 'Opens a form in the pane: the textbook’s own numbers, a section a line, or one problem written out.',
    },
    {
      id: 'edit-problem',
      label: 'Edit the text, or This is the wrong problem',
      does: 'Opens a form over the problem: its number and page in the textbook, or its text. Saving finds it again.',
    },
    {
      id: 'edit-note',
      label: 'Edit the note, in the problem menu',
      does: 'The note turns into a text box, one instruction a line.',
    },
  ],
  data: [
    {
      reads:
        'The assignment (name, due, time left, time spent) and its problems with their labels, pages, statements, figures, parts and help',
      call: 'sample',
      before:
        'Which set, from the tab. Nothing in the pane is drawn until the set is in (loading D2).',
    },
  ],
  remembers: [
    {
      what: 'The problem you were on',
      per: 'Set',
      for: 'Until you move to another problem, across visits.',
    },
    {
      what: 'Whether you were on the summary, as a place beside the problem',
      per: 'Set',
      for: 'Until you leave the summary; today only until the page closes.',
    },
  ],
  inputs: [
    { name: 'loading', does: 'Draws its quiet form: its column, empty.' },
    { name: 'set', does: 'The set and its problems.' },
    { name: 'startAt', does: 'The problem to open on.' },
    {
      name: 'startSummary',
      does: 'Opens on the summary when true.',
    },
    {
      name: 'memory',
      does: 'Where the current problem of each assignment is remembered.',
    },
    {
      name: 'today',
      does: 'The day Due soon counts from (the design page and tests).',
    },
    {
      name: 'onOpenPage',
      does: 'Called to open a page with the problem’s box.',
    },
    {
      name: 'onAsk',
      does: 'Called with the problem to ask about.',
    },
    {
      name: 'onBackToCourse',
      does: 'Called when Back to the course is pressed.',
    },
    {
      name: 'can',
      does: 'What can be done for a problem; the rest is not shown.',
    },
    { name: 'onMark', does: 'Called when a problem is marked done, or not.' },
    { name: 'onRemove', does: 'Called with the problem to remove.' },
    { name: 'onMove', does: 'Called to move a problem one place.' },
    { name: 'onEditProblem', does: 'Called with the problem typed again.' },
    { name: 'onNote', does: 'Called with the note’s new lines.' },
    { name: 'onAdd', does: 'Called with the problems typed in Add problems.' },
    { name: 'onEdit', does: 'Called with the new name and due date.' },
    { name: 'onTurnIn', does: 'Called when it is turned in, or taken back.' },
    { name: 'onDelete', does: 'Called to remove the assignment.' },
    { name: 'onPrint', does: 'Called to print the worksheet.' },
    {
      name: 'onBox',
      does: 'Called to box a problem on the page, or a new one.',
    },
    { name: 'onProblem', does: 'Called with the problem on screen.' },
    {
      name: 'onProblemMenu',
      does: 'Called with the problem menu item picked.',
    },
    {
      name: 'onFix',
      does: 'Called with the fix the student picked.',
    },
  ],
  priority: {
    first:
      'The problem you are on, then how far through the assignment you are.',
    main: 'mark-done',
  },
  sizes: {
    gives: [
      'The pane’s content is at most 760 wide, centred',
      'The strip wraps to more rows',
    ],
  },
  rules: {
    cite: [
      'smallest-help-first',
      'student-decides',
      'work-first',
      'material-is-main',
      'honest-waits',
      'failure-says-what',
      'one-primary',
      'sentence-case',
    ],
  },
  log: 'web/src/units/work/log.md',
  decisions: [
    {
      id: 'work-d27',
      decision:
        'Editing a problem, saying it is the wrong one, and pasting its text are one form: the reference and its page, or the text. Saving finds it again.',
      why: 'All three say what the problem really is. The page is the quickest fix for a wrong find.',
      beat: 'A form for each',
      date: '2026-12-25',
    },
    {
      id: 'work-d24',
      decision:
        'Adding, the note, and the name and due date are small forms in the pane, where the thing is. Adding asks which: from the textbook, or written out.',
      why: 'The menu named them and none was designed. PSet looks up one kind and not the other, and guessing which was typed would be wrong at times.',
      beat: 'Dialogs; guessing from what is typed',
      date: '2026-12-25',
    },
    {
      id: 'work-d25',
      decision:
        'The pane draws the set it is given and says what the student did. What the screen can’t do yet is not in the menus.',
      why: 'The set is the server’s, and changes under the pane. A menu item that does nothing is worse than none.',
      beat: 'Its own copy of the set (work-d7)',
      date: '2026-12-25',
    },
    {
      id: 'work-d26',
      decision: 'A removed problem is said in the page’s one toast, with Undo.',
      why: 'One place for Undo (undo-toast-d3). Replaces the floating box (work-d22).',
      beat: 'A second floating box in the pane',
      date: '2026-12-25',
    },
    {
      id: 'work-d1',
      supersededBy: 'work-d8',
      decision:
        'The header is the assignment line (name, badge, due date, time left) without a progress bar or count, then the strip, which is the progress.',
      why: 'Jack picked "Set line + strip (Recommended)": the tab already names the set (P5).',
      beat: 'Strip only; a big title',
      date: '2026-10-21',
    },
    {
      id: 'work-d2',
      decision:
        'Remove is immediate, with "Removed 4.62 · Undo" for six seconds and no confirm.',
      why: 'Jack picked "Undo, no confirm (Recommended)": finding #7 (P8).',
      beat: 'Confirm and no undo',
      date: '2026-10-21',
      supersededBy: 'work-d22',
    },
    {
      id: 'work-d3',
      decision:
        'Turn in warns on an unfinished set ("3 of 8 aren’t done. Turn in anyway?"); once turned in, Take back sits where Turn in was.',
      why: 'Jack picked "Warn, and Take back (Recommended)": finding #8 (P9).',
      beat: 'Only when all done; no Turn in',
      date: '2026-10-21',
    },
    {
      id: 'work-d4',
      decision:
        'The page link opens the page and outlines the problem\u2019s box; Ask about this opens Ask with "About 4.62" as a chip. The pane only tells the workspace.',
      why: 'Jack picked "Page, problem outlined (Recommended)" and "A chip in Ask (Recommended)" (P6, P11).',
      beat: 'Page only; the problem quoted in full',
      date: '2026-10-21',
    },
    {
      id: 'work-d5',
      decision:
        'The current problem of each assignment is remembered, so reopening lands where the student left; the pane keeps it while open, until the workspace does.',
      why: 'Assumed in the work pane grill (S8); keep-the-place.',
      beat: 'Always the first problem',
      date: '2026-10-21',
    },
    {
      id: 'work-d6',
      decision:
        'Next goes to the next problem still to do after this one; on the last it goes to the summary.',
      why: 'Assumed in the work pane grill.',
      beat: 'Next in plain order',
      date: '2026-10-21',
    },
    {
      id: 'work-d7',
      decision:
        'The pane is built on its own, on the design page; the workspace swaps it in for its stand-in once both have merged.',
      why: 'Jack, 2026-10-21: "Build along side."',
      beat: 'Waiting for the workspace',
      date: '2026-10-21',
    },
    {
      id: 'work-d8',
      decision:
        'The navigator is the segments bar, with no line under it; the set line drops its progress bar and "3 of 8" and keeps the name, badge, time left and due date.',
      why: 'Jack: "Lets go with the segments"; on the segments, the line and "3 of 8": "Don\'t these show the same thing?"; "We don\'t need the title twice".',
      beat: 'Boxes of numbers; a progress bar and count in the set line',
      date: '2026-10-21',
      supersededBy: 'work-d21',
    },
    {
      id: 'work-d9',
      decision:
        'Segments are coloured by state (done, started, not started, working, queued, failed); the current one is underlined.',
      why: 'Jack: "Also have the colors of the bar represent the state of the question".',
      beat: 'Accent and danger only; an outer outline',
      date: '2026-10-21',
    },
    {
      id: 'work-d10',
      decision:
        'The current problem is marked by an underline in its segment\u2019s colour, and only that.',
      why: 'Jack: "go with the underline, drop the others", then "Can we make the line the same color as the segment".',
      beat: 'Taller and inset segments',
      date: '2026-10-21',
    },
    {
      id: 'work-d11',
      decision:
        'The summary is the last stop after the segments: a flag at the end of the bar opens it any time, Next on the last problem goes to it, a segment returns.',
      why: 'Jack: "Also the finished page doesnt look the best. Can we include some light stats?" and, on how to reach it, "A last stop after the segments".',
      beat: 'A finish card only after the last problem; a button in the set line',
      date: '2026-10-21',
    },
    {
      id: 'work-d12',
      decision:
        'The summary replaces the finish card. A finished or turned-in assignment opens on it; an unfinished one on its remembered problem.',
      why: 'Jack: "how to get to it and see it, and switch to and from it"; reopen: "The summary".',
      beat: 'Reopening on the last problem',
      date: '2026-10-21',
    },
    {
      id: 'work-d13',
      decision:
        'Turn in is on the summary and in the assignment menu; an unfinished assignment still asks first. Take back is in both places.',
      why: 'Jack: "On the summary, plus the set menu".',
      beat: 'Turn in only in the menu',
      date: '2026-10-21',
    },
    {
      id: 'work-d14',
      decision:
        'Anything that stands alone in the pane (the summary, an assignment with no problems, a problem being found or not found) is centred, across and down.',
      why: 'Jack: "Make sure every part of the panel looks good when not expanded or empty. For example we should center what we can vertically and horizontally."',
      beat: 'Standing at the top with empty space under',
      date: '2026-10-21',
      supersededBy: 'work-d20',
    },
    {
      id: 'work-d15',
      decision:
        'Once every problem is done or the set is turned in, the set line drops the due badge and shows a neutral "Done" or "Turned in" tag.',
      why: 'Coordinator, 2026-10-21: a finished set still showed "Due soon" or "Overdue", which no longer means anything.',
      beat: 'A due badge on a finished set',
      date: '2026-10-21',
    },
    {
      id: 'work-d16',
      decision:
        'The summary is a box like a list, and shows no due date; the assignment line keeps it. The rulebook gets say-it-once.',
      why: 'Jack: "Can we show these a bit more github-y" and "Shown in two spots. This should be a rule, avoid duplication where possible".',
      beat: 'Due on both the summary and the set line',
      date: '2026-10-21',
    },
    {
      id: 'work-d17',
      supersededBy: 'work-d18',
      decision:
        'Four summary looks to compare: A box, B like Home, C plain, D tiles. All say the same and none shows a due date.',
      why: 'Jack: "the set panel summary page still looks not my favorite, almost too github-y now. lest A/B some options".',
      beat: 'The one GitHub box',
      date: '2026-10-21',
    },
    {
      id: 'work-d18',
      supersededBy: 'work-d19',
      decision:
        'The summary is the plain look only. Four ways to reach it are compared: the flag, a label after the bar, a link in the assignment line, one more segment.',
      why: 'Jack: "lets go with C. Still dont like the summary as that icon at the end, lets A/B that now".',
      beat: 'Four summary looks; only the flag',
      date: '2026-10-21',
    },
    {
      id: 'work-d19',
      decision:
        'The summary is reached by a "Summary" label after the bar, underlined in its own colour while it shows; Next on the last problem goes there too.',
      why: 'Jack: "B, then approved, make sure the bar is the similar color as the text".',
      beat: 'A flag icon; a link in the set line; one more segment',
      date: '2026-10-21',
    },
    {
      id: 'work-d20',
      decision:
        'Only the summary and an empty assignment stand alone, centred. A problem being found or not found keeps the loaded layout.',
      why: 'Fable review: the heading and actions moved from centred to top left when the problem arrived, a jump on load.',
      beat: 'Centring a problem being found (work-d14)',
      date: '2026-11-09',
    },
    {
      id: 'work-d21',
      decision:
        'The header is one plain line, 44px, always one line: due tag, due date, time left muted, the menu at the right. No name: the path and tab say it.',
      why: 'Jack: "One line, no name (Recommended)": "Problem set 4" showed three times in 130px (ideas/fable-review-grill.md D3).',
      beat: 'The boxed set line keeping the name (work-d8)',
      date: '2026-11-09',
    },
    {
      id: 'work-d22',
      decision:
        'Remove\'s "Removed 4.62 · Undo" box stays 10 s, as every Undo does; it floats because a removed problem has no row to stay in.',
      why: 'Jack: "Row in place, 10 s (Recommended)" (ideas/fable-review-grill.md D4).',
      beat: 'Six seconds (work-d2)',
      date: '2026-11-09',
    },
    {
      id: 'work-d23',
      decision:
        "Its quiet form is its column at the pane height, empty: the due tag, the date, the strip and the problem are all the set's, so nothing is drawn before it.",
      why: 'Jack, 2026-11-16: "Hold the old screen" and "Stop at first unknown" (ideas/skeleton-grill.md D1, D2).',
      beat: 'WorkSkeleton: the set line, a strip and a problem or summary as bars',
      date: '2026-11-16',
    },
  ],
});
