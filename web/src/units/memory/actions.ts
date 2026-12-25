/** What can be done to memories. Adding and saving say whether they took: a
 *  refused one keeps what was typed. */
export interface MemoryActions {
  add: (text: string) => Promise<boolean>;
  save: (id: string, text: string) => Promise<boolean>;
  keep: (id: string) => void;
  /** At once, with Undo in the page's toast. */
  forget: (id: string) => void;
}

/** For the design page: nothing is kept. */
export const SAMPLE_ACTIONS: MemoryActions = {
  add: () => Promise.resolve(true),
  save: () => Promise.resolve(true),
  keep: () => undefined,
  forget: () => undefined,
};
