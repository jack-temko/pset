import { post } from '@/api/client';
import type { Done, Undone } from '@/api/gen/action';
import { ACTIONS, type ActionId, type ActionInputs } from '@/api/gen/actions';
import type { Condition } from '@/api/gen/condition';

/**
 * Everything the student does goes through here: one route per action,
 * `POST /api/actions/{id}`, typed by the generated catalog, so a wrong input
 * is a compile error and not a 400. A refusal throws the server's ApiError
 * (`action.blocked`, your input, a conflict), like any other call.
 *
 * Nothing here touches what is on screen: the change stream brings the new
 * copies, and the store keeps the higher seq (`Done.seq` says how far the
 * log had got, so a screen can wait for its copy to catch up).
 *
 * Actions and undos reach the server one at a time, in the order the student
 * made them: Ctrl+Z pressed just after a rename takes back the rename, not
 * the action before it, and a click on Undo and a Ctrl+Z can't both take back
 * the same action.
 */
let writes: Promise<unknown> = Promise.resolve();

/** Runs `send` after every write before it has been answered. A refusal is
 *  the caller's; the next write goes regardless. */
function inOrder<T>(send: () => Promise<T>): Promise<T> {
  const p = writes.then(send);
  writes = p.catch(() => undefined);
  return p;
}

export function runAction<A extends ActionId>(
  id: A,
  input: ActionInputs[A],
): Promise<Done> {
  return inOrder(() => post<Done>(`/api/actions/${id}`, input));
}

/** A reply Undo can take back. The server leaves `action` out when there is
 *  nothing to undo (it changed nothing, or can't be undone), and Undo is
 *  offered only then: an Undo with no id would take back something else. */
export const canUndo = (done: Done): done is Done & { action: string } =>
  done.action !== undefined && done.action !== '';

/** Takes one action back: the Undo on "Removed Problem set 4. Undo". */
export const undoAction = (action: string): Promise<Undone> =>
  inOrder(() => post<Undone>('/api/undo', { action }));

/** Ctrl+Z: the newest action of the student's not yet undone. Pressed again,
 *  it walks further back; it never toggles. */
export const undoNewest = (): Promise<Undone> =>
  inOrder(() => post<Undone>('/api/undo', { newest: true }));

/** Puts back what an undo took back: an undo is an action, and undoing it is
 *  redo. */
export const redo = (undone: Undone): Promise<Undone> =>
  undoAction(undone.undo);

/** What a missing condition says at the action it blocks: what is wrong and
 *  how to fix it. */
export function blockedText(c: Condition): string {
  const said = [c.error?.what, c.error?.fix].filter((s) => s !== undefined);
  return said.length > 0
    ? said.join(' ')
    : 'Something it needs is missing. Settings says what.';
}

/**
 * The condition that stops an action from running, if one does: the first of
 * its `needs`, in the catalog's order as the server checks them, that does
 * not hold (C5: said at the action, before the student
 * tries). A condition the page has no copy of yet is taken to hold, so a
 * button is never greyed out by a list still loading; the server refuses it
 * with `action.blocked` if it doesn't.
 */
export function blockedBy(
  id: ActionId,
  conditions: readonly Condition[],
): Condition | undefined {
  for (const need of ACTIONS[id].needs) {
    const c = conditions.find((x) => x.id === need);
    if (c !== undefined && !c.holds) return c;
  }
  return undefined;
}
