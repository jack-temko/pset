import type { ReadLine } from './sample';

/** Everything the course page and the list pages do to a course's things.
 *  A rename settles once the new name is on screen, so its field can stay
 *  until then. The rest say their own result: a new row, or the toast. */
export interface CourseActions {
  /** Assignment sheets to read in; each is reviewed before it is added. */
  addSheets: (files: readonly File[]) => void;
  /** An assignment with no problems yet, by name. */
  addSet: (title: string) => void;
  addMaterials: (files: readonly File[]) => void;
  rename: (name: string) => Promise<void>;
  remove: () => void;
  renameSet: (id: string, title: string) => Promise<void>;
  removeSet: (id: string) => void;
  renameMaterial: (id: string, title: string) => Promise<void>;
  removeMaterial: (id: string) => void;
  /** Between Textbooks and Materials. */
  moveMaterial: (id: string, textbook: boolean) => void;
  /** A corrected file in the place of the one it has. */
  newVersion: (id: string, file: File) => void;
  /** Runs a failed reading again, by its incident. */
  tryAgain: (incident: string) => void;
  /** Adds the kept lines of a sheet that was read. */
  importRead: (id: string, kept: readonly ReadLine[]) => void;
  dismissRead: (id: string) => void;
  /** Where what a reading waits on is fixed. */
  openSettings: () => void;
}

const nothing = () => undefined;
const settled = () => Promise.resolve();

/** For the design page: nothing happens. */
export const SAMPLE_ACTIONS: CourseActions = {
  addSheets: nothing,
  addSet: nothing,
  addMaterials: nothing,
  rename: settled,
  remove: nothing,
  renameSet: settled,
  removeSet: nothing,
  renameMaterial: settled,
  removeMaterial: nothing,
  moveMaterial: nothing,
  newVersion: nothing,
  tryAgain: nothing,
  importRead: nothing,
  dismissRead: nothing,
  openSettings: nothing,
};
