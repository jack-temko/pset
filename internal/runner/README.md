# runner

Every piece of PSet's background work, as steps (`ideas/backend-courses-grill.md`,
D3 and D4; `ideas/errors-grill.md`). A step's state is a row in the store's
`steps` table, logged like any change, so the page sees each step move. What a
step makes lives in its own table.

- **Pipelines.** A `Pipeline` is the steps of one kind of subject, in order. A
  `Handler` names the steps it waits for (default: every step before it), whether
  it is **lazy** (made `not_asked`, run only when asked), the **model** whose limit
  it counts against, and an **input** hash. `Start` makes a new subject's steps
  inside the caller's `store.Write`; `Wake` after the commit.
- **Scheduling.** Highest priority first, then oldest. A step runs when it is
  waiting with no incident (or retrying and due), the steps it waits for are done,
  its subject is not removed, and its model is under its limit (default 2). A
  running step whose subject is removed is **paused**: back to waiting, and it
  carries on if the removal is undone.
- **Tries.** A run that is shut down, paused or cut short by a crash is not a try.
  Asking a step again (`Ask`, Try again, out of date, a healed condition) starts
  its tries over.
- **Stopped.** `Stop` is the student's Stop on a step on its way (an Ask answer):
  its state is `stopped` at once, its run is cancelled, what it made stays, and
  there is no incident. A handler asks `Stopped(ctx)` to tell it from PSet closing
  or a removed subject, after which the step runs again. A run that ends as Stop
  lands stays stopped. The handler's `Stopped` marks what the step was making, in
  the same write as its state, again when the run ends, and at the next start if
  PSet went away first. `Ask` starts it over, once that run has ended.
- **Failure, by its catalog kind.** `passing`: tried again after 8 s, 30 s, 2 min,
  three tries in all; still failing, it waits on the condition its entry clears
  (the provider), or fails. `waiting_on_you`: the step waits on one incident per
  cause, shared by every step waiting on it, and the condition stops holding.
  Anything else fails the step with an incident on its subject. A cause the
  computer shows (a full disk, Poppler missing, the database unwritable) is named
  first by `condition.Cause`, whatever entry the step wrapped it in.
- **Healing.** `Holds(condition)` heals its incidents and runs what waited on it.
  It is called by saving a key (key, credit), a passing health check in Settings,
  Try again on a waiting incident (`TryAgain`), and any model call that works
  (key, credit, provider). While steps wait on credit or the provider, the oldest is
  let run every five minutes to find out (`probe`). A step let run by a probe or by
  another's working call gets one try, and at most `maxProbes` of them, each probe's
  wait twice the last: it may be failing for its own sake, and paying each time.
  Those by a working call are spaced too, up to half an hour (`spaced`), so a burst
  of trouble beside work that goes on doesn't use them up.
  After that it waits for Try again.
- **Out of date.** `Changed(subject)` re-hashes its done steps: an eager step
  whose inputs changed runs again, a lazy one goes `out_of_date` until asked, and
  back to `done`, unrun, if its inputs are again what it was made from (Undo). A
  step that finishes checks again, in case its inputs moved while it ran.
  What read its last output is put back just before it is done, so a step after
  both never starts on one made from what is gone.
  `Touched(things...)` is `Changed` for each thing and every thing that owns it,
  by the store's dependency map (`Store.Owners`: a question, its set, its
  course), each once: what is built from what a thing owns (a set's ranking,
  from its questions and their finds) runs again when one of them changes. A
  step that finishes touches its subject; the action catalog touches what each
  action and undo changed (`Catalog.OnTouched`, read from the change log).
  A lazy step that failed stays failed until it is asked for: it made nothing to
  be out of date.
- **Steps that go together.** A lazy step with `With` goes with another (a guide's
  check with its guide): once that one is done, this one is done on the same
  inputs, on its way, or failed. The scheduler keeps it so before each look for
  work (`settleLazy`), so no run, edit or Undo can leave it behind. `Outdate` says
  what it had looked at is made again. A lazy step waiting behind a failed one goes
  back to not asked or out of date there too, rather than wait for good.
- **Not ready.** A step that returns `Later(wait, reason)` runs again after the
  wait, with no try counted and no failure said; the reason is its activity
  ("Waiting for the problems to be found").
- **Nothing to work on.** A lazy step that returns `NotAsked(reason)` goes back to
  `not_asked`, with no failure said, until it is asked again: a guide's check when
  the guide failed.
- **Model calls.** One client for the whole run (`Run.Client`), reading the key
  saved now. `Run.Request` keys each call to its step in the `calls` table: a
  step's usage is the sum of its calls, and they go with it.
