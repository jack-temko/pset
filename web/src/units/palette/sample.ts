import type { PaletteItem } from './search';

export const ITEMS: readonly PaletteItem[] = [
  { id: 'd', label: 'Mark done', group: 'Actions', shortcut: 'd' },
  { id: 'j', label: 'Next problem', group: 'Actions', shortcut: 'j' },
  { id: 'n', label: 'Edit the note', group: 'Actions', shortcut: 'n' },
  { id: 'add', label: 'Add problems', group: 'Actions', shortcut: '+' },
  { id: 'z', label: 'Undo', group: 'Actions', shortcut: 'ctrl+z' },
  { id: 'home', label: 'Home', group: 'Go to', shortcut: 'g' },
  { id: 'settings', label: 'Settings', group: 'Go to', shortcut: ',' },
  ...['4.58', '4.60', '4.61', '4.62'].map((label) => ({
    id: label,
    label,
    note: 'Problem set 4',
    group: 'Problems',
    onSearch: true,
  })),
  { id: 'c1', label: 'Circuits I', group: 'Courses' },
  { id: 'c2', label: 'Signals and systems', group: 'Courses' },
  {
    id: 's4',
    label: 'Problem set 4',
    note: 'Circuits I',
    group: 'Assignments',
    onSearch: true,
  },
  {
    id: 's5',
    label: 'Problem set 5',
    note: 'Circuits I',
    group: 'Assignments',
    onSearch: true,
  },
  {
    id: 'm1',
    label: 'Problems and solutions in circuits',
    note: 'Circuits I',
    group: 'Materials',
    onSearch: true,
  },
];

export const BLOCKED: readonly PaletteItem[] = [
  {
    id: 'm',
    label: 'Add material',
    group: 'Actions',
    shortcut: 'm',
    blocked:
      'PSet can’t read PDFs on this computer. Install Poppler: Settings shows how.',
  },
  ...ITEMS.slice(4, 7),
];
