import type { Done } from '@/api/gen/action';
import type { Assignment } from '@/api/gen/work';
import type { CourseActions } from '@/units/course/actions';

import { importGroups, removedText } from './course';
import { store } from './resources';
import { act } from './said';
import { sayRefused } from './undo';
import { stage } from './uploads';

/** What the course page and the list pages need to know to act: which course
 *  is on screen, and what things are called, for the toast. */
export interface Acting {
  /** The course new things go into; the list pages add nothing. */
  courseId?: string;
  courseName?: string;
  /** What a set or a material is called now. */
  nameOf: (id: string) => string;
  /** What a sheet was read into. */
  assignmentOf?: (readId: string) => Assignment | undefined;
  /** An empty assignment was made: open it. */
  onSet?: (setId: string) => void;
  onSettings?: () => void;
  /** The course was removed: leave its page. */
  onRemoved?: () => void;
}

/** Settles once the change an action made is on the page. A refusal has been
 *  said already and has nothing to wait for. */
const shown = async (done: Promise<Done | undefined>): Promise<void> => {
  const d = await done;
  if (d !== undefined) await store.caughtUp(d.seq);
};

/** Uploads each file, then runs its action, one after another so they are
 *  listed in the order picked. One refused is said, and the rest still go. */
async function each(
  files: readonly File[],
  run: (uploadId: string) => Promise<unknown>,
): Promise<void> {
  for (const f of files) {
    try {
      const { id } = await stage(f);
      await run(id);
    } catch (e) {
      sayRefused(e);
    }
  }
}

/** A removal, said with what went with it. */
async function removed(
  run: Promise<Done | undefined>,
  name: string,
  say: (text: string, done: Done) => void,
): Promise<boolean> {
  const done = await run;
  if (done === undefined) return false;
  say(removedText(name, done), done);
  return true;
}

export function courseActions(
  a: Acting,
  say: (text: string, done: Done) => void,
): CourseActions {
  const courseId = a.courseId ?? '';
  return {
    addSheets: (files) =>
      void each(files, (uploadId) => act('read.start', { courseId, uploadId })),
    addMaterials: (files) =>
      void each(files, (uploadId) =>
        act('material.add', { courseId, uploadId }),
      ),
    addSet: (title) => {
      void act('set.add', { courseId, title, due: '' }).then((done) => {
        if (done?.id !== undefined) a.onSet?.(done.id);
      });
    },
    rename: (name) => shown(act('course.rename', { id: courseId, name })),
    remove: () => {
      void removed(
        act('course.remove', { id: courseId }),
        a.courseName ?? 'the course',
        say,
      ).then((went) => {
        if (went) a.onRemoved?.();
      });
    },
    renameSet: (id, title) => shown(act('set.rename', { id, title })),
    removeSet: (id) =>
      void removed(act('set.remove', { id }), a.nameOf(id), say),
    renameMaterial: (id, title) => shown(act('material.rename', { id, title })),
    removeMaterial: (id) =>
      void removed(act('material.remove', { id }), a.nameOf(id), say),
    moveMaterial: (id, textbook) =>
      void act(
        'material.textbook',
        { id, textbook },
        `Moved ${a.nameOf(id)} to ${textbook ? 'Textbooks' : 'Materials'}.`,
      ),
    newVersion: (id, file) =>
      void each([file], (uploadId) =>
        act('material.version', { id, uploadId }),
      ),
    tryAgain: (id) => void act('incident.try_again', { id }),
    importRead: (readId, kept) => {
      const from = a.assignmentOf?.(readId);
      if (from === undefined) return;
      const groups = importGroups(from, kept);
      const n = kept.reduce((sum, l) => sum + l.problems, 0);
      void act(
        'read.import',
        { readId, groups },
        `Added ${String(n)} ${n === 1 ? 'problem' : 'problems'}.`,
      );
    },
    dismissRead: (id) =>
      void act('read.dismiss', { id }, 'Dismissed the reading.'),
    openSettings: () => a.onSettings?.(),
  };
}
