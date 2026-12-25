import { errorView } from '@/api/client';
import type { Done } from '@/api/gen/action';
import type { ActionId, ActionInputs } from '@/api/gen/actions';

import { runAction } from './actions';
import { sayDid, sayRefused } from './undo';

/**
 * Runs an action from a screen and says what the student needs to hear,
 * in the page's one toast:
 *
 * - `said`, when given, with Undo beside it: for an action whose result is
 *   not where the student is looking (a removed row is gone from its list).
 *   One that shows its own result (a rename) gives none.
 * - why, when the server refused it.
 *
 * Never rejects: `undefined` means it was refused and has been said.
 */
export async function act<A extends ActionId>(
  id: A,
  input: ActionInputs[A],
  said?: string,
): Promise<Done | undefined> {
  try {
    const done = await runAction(id, input);
    if (said !== undefined) sayDid(said, done);
    return done;
  } catch (e) {
    sayRefused(e);
    return undefined;
  }
}

/** Runs an action from a form. Why it was refused is the form's to say, by
 *  what was typed, so it is returned: nothing means it took. */
export async function actFromForm<A extends ActionId>(
  id: A,
  input: ActionInputs[A],
): Promise<string | undefined> {
  try {
    await runAction(id, input);
    return undefined;
  } catch (e) {
    const { what, fix } = errorView(e);
    return fix === undefined ? what : `${what} ${fix}`;
  }
}
