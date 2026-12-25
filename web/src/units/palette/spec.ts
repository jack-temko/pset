import { defineSpec } from '@/design/spec';

export default defineSpec({
  id: 'palette',
  kind: 'component',
  title: 'Palette',
  group: 'Navigation',
  purpose:
    'Ctrl+K: everything the student can do here with its key, and every course, assignment, problem and material by name.',
  states: [
    {
      id: 'open',
      name: 'Just opened',
      when: 'Nothing typed: what this screen can do, each with its key, then where to go and the courses.',
      text: 'Mark done',
    },
    {
      id: 'typed',
      name: 'Narrowed',
      when: 'Something typed: every name that has it, best fit first in each group, assignments and materials included.',
      text: 'Problems and solutions',
    },
    {
      id: 'blocked',
      name: 'A blocked action',
      when: 'Something an action needs is missing: its row is muted and says what, before it is tried. Picking it goes to Settings.',
      text: 'Install Poppler',
    },
    {
      id: 'none',
      name: 'Nothing found',
      when: 'No name has what was typed: one quiet line.',
      text: 'Nothing here is called that',
    },
  ],
  stress:
    'Forty materials with 97 character names in courses as long: a row is one line, and the list scrolls under the field.',
  flows: [
    { id: 'do', name: 'Do something', steps: ['type', 'pick'] },
    { id: 'leave', name: 'Leave it', steps: ['close'] },
  ],
  actions: [
    {
      id: 'type',
      label: 'The field',
      does: 'Narrows the list as it is typed. Every word must be in the name, or in the course beside it.',
    },
    {
      id: 'pick',
      label: 'Enter, or a press on a row',
      does: 'Closes the palette and does it, or goes there. The arrows move, round from the last to the first.',
    },
    {
      id: 'close',
      label: 'Escape, or a press outside',
      does: 'Closes it; the cursor goes back where it was.',
    },
  ],
  inputs: [
    { name: 'items', does: 'Every row, its group and its key.' },
    { name: 'startQuery', does: 'What is typed as it opens.' },
    {
      name: 'floating',
      does: 'Over the page; false on the design page.',
    },
    { name: 'onPick', does: 'Called with the row picked.' },
    { name: 'onClose', does: 'Called when it is left.' },
  ],
  priority: { first: 'The field, then the first row.', main: 'pick' },
  sizes: { gives: ['Names truncate', 'The list scrolls'] },
  rules: { cite: ['sentence-case', 'failure-says-what', 'say-it-once'] },
  decisions: [
    {
      id: 'palette-d1',
      decision:
        'It opens on what this screen can do, with keys. Problems, assignments and materials show once something is typed.',
      why: 'It is where the keys are learned (C1), and a list of every material would bury them. The session’s call, for Jack to judge.',
      beat: 'Everything at once; an empty list; recent things first',
      date: '2026-12-25',
    },
    {
      id: 'palette-d2',
      decision:
        'A blocked action stays in the list, muted, with the reason under it. Picking it goes to Settings, where it is fixed.',
      why: 'C5: said at the action, before the student tries.',
      beat: 'Leaving it out; saying it only once picked',
      date: '2026-12-25',
    },
    {
      id: 'palette-d3',
      decision:
        'Names only, all words in any order, accents ignored. No guessing at misspellings.',
      why: 'C3 chose names only. A near match on a problem number would open the wrong problem.',
      beat: 'Fuzzy matching; searching inside materials',
      date: '2026-12-25',
    },
  ],
});
