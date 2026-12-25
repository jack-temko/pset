# A stateless core

## Status

**Idea** (Jack, 2026-12-02). Not now: after the first version ships. Written down so
the rest of the rewrite does not move away from it.

## Information

### What Jack asked for

"Some sort of stateless function architecture, where everything passes through
functions to get modified, relationships are stored more easily, and the complex
interactions can be managed better."

### The diagnosis

The hard bugs of this rewrite have all been one kind: **derived data kept as mutable
state**, with flags saying whether it is still right. Examples are a material's title
written by a step and then not undone, "out of date" marks on guides, the textbook
falling back while a version is read in, and Undo refusing actions that started steps.
Each needed a special rule. The fix is not more rules. It is to stop storing derived
data as something that changes, and to compute it as a function of what it was made
from.

### The shape: functional core, imperative shell

This is a known pattern. Elm and Redux reducers, Datomic's immutable facts, Bazel and
Nix's build graphs, and Salsa, the incremental engine under rust-analyzer, all use it.

1. **Facts are immutable; the student's choices are the only mutable state.** A
   version, a find, a reading or a guide is never edited. A new one is made, and a
   small pointer says which is current. Versions (#123) already work this way, for
   materials. Undo then only moves pointers and flips the student's own values, so it
   is always exact.
2. **Every action is a pure function**: `plan(state, input) -> (changes, effects)`.
   It reads a snapshot and returns the rows to write and the steps to start. It never
   touches the database. One executor applies the plan in one transaction and logs it.
   Actions become table tests with no database, and "what would this do" (a preview,
   a dry run, Ask proposing an action) is free. The action catalog (`do.Write`) is
   halfway there: its writes are already funnelled, but they are still imperative SQL
   inside the callback.
3. **Derived data is a memoized function of its inputs, keyed by their hash.** A step
   is `find(problem text, version id, prompt version) -> find`. If the inputs hash to
   a key already computed, the result is reused. If an input changes, the key changes
   and a new result is computed; the old one stays for whoever points at it. "Out of
   date" stops being a flag and becomes "the current key differs". The runner's
   `input_hash` is the seed of this.
4. **Relationships are declared once, as data.** The dependency map (`deps.go`)
   already drives visibility, the purge and removal messages. Taken further, the same
   declaration generates the foreign keys, the cascade, what a removal hides, what a
   change invalidates, and what the page must re-read. A new kind of thing is one
   entry, not edits in six places.
5. **The shell stays thin**: HTTP, the model client, files and the clock. Each sits
   behind an interface the core never imports.

### How we would get there (incrementally, no big bang)

1. After v1: move one action family (sets and questions) to `plan` and `apply`, with a
   test helper that runs a plan against a snapshot. Keep both styles side by side.
2. Make derived rows immutable where they are not yet: finds, readings and guides each
   get a content key and a `current` pointer on their owner, as versions did.
3. Replace "out of date" marks and echoes with key comparison. The page asks for the
   current key; the stream says which pointers moved.
4. Generate the schema's link plumbing (FKs, purge order, triggers) from the
   dependency map.

### What it costs

- More rows, since old results are kept until purged. That is cheap at PSet's scale,
  and the purge already exists.
- A second way of writing actions during the move. Mitigated by moving one family at
  a time.
- Honestly: a rewrite inside a rewrite if done at once. It is worth it step by step,
  because each step deletes a class of special cases rather than adding one.
