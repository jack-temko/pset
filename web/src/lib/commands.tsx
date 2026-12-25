import { createContext, useContext, useEffect, useState } from 'react';

/** Something the student can do on this screen now: a row in the palette
 *  and, when it has a key, that key. */
export interface Command {
  /** The catalog's id for an action ("question.done"), or the page's own for
   *  going somewhere ("problem.next"). */
  id: string;
  name: string;
  /** As the catalog writes keys: "d", "shift+x", "ctrl+k". */
  key?: string;
  /** Its heading in the palette; without one it is an action. */
  group?: string;
  /** Listed only once something is typed: there are many like it. */
  onSearch?: boolean;
  run: () => void;
}

/** Where a screen's commands go. A unit on the design page has nowhere: its
 *  keys do nothing there. */
export interface CommandsSink {
  set: (owner: symbol, commands: readonly Command[]) => void;
}
export const CommandsContext = createContext<CommandsSink | undefined>(
  undefined,
);

/** Declares what the component can do while it is on screen. */
export function useCommands(commands: readonly Command[]): void {
  const sink = useContext(CommandsContext);
  const [owner] = useState(() => Symbol('commands'));
  // Each render's own, so a command acts on what is on screen now.
  useEffect(() => {
    sink?.set(owner, commands);
  });
  useEffect(
    () => () => {
      sink?.set(owner, []);
    },
    [sink, owner],
  );
}
