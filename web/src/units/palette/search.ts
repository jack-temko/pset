/** One row: something to do, or somewhere to go. */
export interface PaletteItem {
  id: string;
  label: string;
  /** Its heading: "Actions", "Assignments". Rows of one group are together. */
  group: string;
  /** Beside the label, muted: the course a thing is in. */
  note?: string;
  /** Its shortcut, as the catalog writes it. */
  shortcut?: string;
  /** Why it can't be done yet; picking it goes to what fixes it. */
  blocked?: string;
  /** Listed only once something is typed. */
  onSearch?: boolean;
}

/** The most rows of one group: past it, typing more finds the rest. */
export const GROUP_CAP = 8;

const plain = (s: string) =>
  s
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '');

/** How well a row fits: every word typed must be in its name or its note.
 *  0 the name starts with it all, 1 a word of the name starts with the first
 *  word, 2 it is somewhere; nothing when a word is missing. */
function fit(item: PaletteItem, query: string): number | undefined {
  const label = plain(item.label);
  const all = `${label} ${plain(item.note ?? '')}`;
  const words = query.split(/\s+/);
  if (!words.every((w) => all.includes(w))) return undefined;
  if (label.startsWith(query)) return 0;
  return label.split(/[^\p{L}\p{N}.]+/u).some((w) => w.startsWith(words[0]))
    ? 1
    : 2;
}

/** The rows for what is typed: the groups keep their order, and in each the
 *  best fit is first. With nothing typed, what this screen can do. */
export function search(
  items: readonly PaletteItem[],
  typed: string,
): PaletteItem[] {
  const query = plain(typed.trim());
  if (query === '') return items.filter((i) => i.onSearch !== true);
  const groups = [...new Set(items.map((i) => i.group))];
  return groups.flatMap((g) =>
    items
      .flatMap((item, at) => {
        if (item.group !== g) return [];
        const rank = fit(item, query);
        return rank === undefined ? [] : [{ item, rank, at }];
      })
      .sort((a, b) => a.rank - b.rank || a.at - b.at)
      .slice(0, GROUP_CAP)
      .map((x) => x.item),
  );
}
