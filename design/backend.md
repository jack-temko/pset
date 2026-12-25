# Backend

The Go backend, built against the finished UI (grilled and decided
2026-09-21). This file owns the layering, the cross-cutting contracts
(ids, routes, errors, events, jobs, the document) and the choice of
models. Each package's own `README.md` owns its tables, its endpoints and
its edge cases.

The UI specs (`workspace.md`, `import.md`, `settings.md`) say _what_ each
screen needs; this file says how the backend is shaped to give it.

## Layers and modules

Split **by feature**. A feature package owns its tables, its behaviour,
its HTTP handlers and its wire types, and nothing else touches its tables.

```
cmd/pset            wiring only: open the db, build features, start jobs, serve
internal/
  library           books, import, pages, scans, contents, search
  homework          sets, questions, locate, walkthroughs, due, worksheet PDF
  ask               turns, the tutor's turn as a job
  memory            the student's preferences for a book
  settings          the key, health, reset, about
  activity          stretches of study, the week's stats
  agent             the tool loop Ask and homework guides both run: the tools,
                    the notes, the rounds
  doc               the document a model writes: block schemas, stream parser, runs, checks, repair, plot sampling
  jobs              the durable queue
  events            the in-process bus and the SSE endpoint
  db                SQLite open, migrations registry, tx helper
  httpx             router helpers, JSON in/out, the error type
  llm pdf ocr execx mathx pagenum probnum   leaves
```

**Dependency rule.** Features import shared packages (`jobs`, `events`,
`db`, `httpx`, `doc`, `agent`) and leaves, **never each other**. When a feature
needs another's data, it declares the smallest interface it needs, in its
own package, and `cmd/pset` passes the real one in:

```go
// package homework
type Pages interface {
    Search(ctx context.Context, book uuid.UUID, q string, k int) ([]Hit, error)
    Text(ctx context.Context, book uuid.UUID, from, to int) (string, error)
}
```

The interface's types are the consumer's own (`homework.Hit`, not
`library.Hit`), so `homework` compiles without `library`. Every
feature is then testable with a ten-line fake.

**Inside a feature**, one file per concern:

| File         | Holds                                                                                  |
| ------------ | -------------------------------------------------------------------------------------- |
| `service.go` | Behaviour. Takes and returns domain types. No HTTP.                                    |
| `store.go`   | Its SQL, and its migrations.                                                           |
| `http.go`    | Handlers: decode, call the service, encode. No logic.                                  |
| `wire.go`    | The JSON types the UI sees, and the event names. The only file the TS generator reads. |
| `README.md`  | Contract, tables, edge cases.                                                          |

**Cross-feature deletes** are foreign keys with `ON DELETE CASCADE`: one
database, so removing a book takes its homework, questions, turns and
activity with it, atomically, without features calling each other.

## Identity and routes

**Everything is addressed by a UUID**, books included. A book's sha256 is
a unique column that catches duplicate imports; it is never an address.

**API routes are flat.** Each resource lives at its own id, and a path
never carries more than one id. Nesting appears only for "the children of
X", to list or create them:

```
GET    /api/books                        POST /api/books           (upload)
GET    /api/books/{id}                   PATCH, DELETE
POST   /api/books/{id}/stop              POST /api/books/{id}/retry
GET    /api/books/{id}/contents
GET    /api/books/{id}/pages/{n}/image?w=
GET    /api/books/{id}/homework          POST /api/books/{id}/homework
POST   /api/books/{id}/assignments/read  (a file, or {url} or {text}, maybe {setId}: starts a read, 202)
GET    /api/books/{id}/assignments/reads (reading, or read and waiting for review)
GET    /api/assignment-reads/{id}        DELETE (dismiss, stopping it)
POST   /api/assignment-reads/{id}/retry  (a failed read, again)
POST   /api/books/{id}/assignments       (the kept due dates: new sets, and updates to sets)
GET    /api/books/{id}/assignments/source (the course page last read)
POST   /api/books/{id}/references        (lines read in the book's numbering, as Add reads them)
GET    /api/homework/{id}                PATCH, DELETE
POST   /api/homework/{id}/questions      (batch of drafts)
POST   /api/homework/{id}/boxed          (one question from boxes drawn on the page)
GET    /api/homework/{id}/worksheet      (PDF)
PATCH  /api/questions/{id}               DELETE
POST   /api/questions/{id}/retry         {page} or {text}
POST   /api/questions/{id}/boxes         (point out a failed find on the page)
POST   /api/questions/{id}/guide         (write the guide for an unwritten question)
GET    /api/questions/{id}/figures/{n}   (a figure's crop, JPEG)
GET    /api/books/{id}/turns             POST /api/books/{id}/turns    DELETE (clear the conversation)
POST   /api/turns/{id}/stop
GET    /api/books/{id}/memories          POST /api/books/{id}/memories
DELETE /api/memories/{id}
GET    /api/due   GET /api/week?since=   POST /api/study
DELETE /api/study                       (clear activity history)
GET    /api/settings  PUT /api/settings  POST /api/settings/test
PUT    /api/settings/profile             (the name)
GET    /api/health    (every condition; fixes are actions, below)
GET    /api/reset (dry run)  POST /api/reset
GET    /api/about     GET /api/events
```

**Browser routes stay as built:** `/books/{id}` and
`/books/{id}/homework/{id}`. The URL reads as where you are, and the book
id opens the workspace without waiting on the homework.

Page numbers on the wire are **PDF indexes**. The UI converts to printed
numbers with the book's page runs (`internal/pagenum`, `lib/pages.ts`).

## The contract with the UI

**Go is the source of truth.** Each feature's `wire.go` is generated into
`web/src/api/gen/<feature>.ts` by tygo (`make gen`), along with the error
codes. Event names are declared beside the wire types and registered by
string in the web's `api/` modules. The generated files are committed;
`make check-gen` fails when they are stale.
`web/src/components/fixtures.ts` is typed against the generated types and
feeds only the components page: a contract change breaks the build, not
the screen.

**The client side.** `web/src/api/client.ts` is one fetch wrapper that
throws a typed `ApiError`. Each feature gets `web/src/api/<feature>.ts`
with its query keys and hooks (`useBooks`, `useHomework`, ...), mirroring
the Go packages one to one. TanStack Query owns fetching and caching.

**Optimistic** for local toggles and order: reveal, got it, turned in,
reorder, remove a question, title and page-number edits. They apply at once
and roll back on failure. Anything that **starts work** (import, add
questions, retry, ask) waits for the server, then shows its real state.

**Every query draws a skeleton first**, per the design system's "nothing
jumps" rule: the Home tiles, bar, due list and shelf; the workspace rail,
transcript and homework list; the Settings fields. Scan images hold their
aspect box.

## Errors

Every error a student can see is an entry in the Go catalog
(`internal/errs`): a dotted id (`key.out_of_credit`), what happened, why,
how to fix it, at most one typed action (`retry`, `open_settings`,
`open_book`, `check_update`, `reload`), a scope and an HTTP status. The
table of all of them is `design/errors.md`, generated; `/errors` shows it in
the app. Spec and reasons: `ideas/error-catalog-grill.md`.

**On the wire** one shape, everywhere: `{id, what, why?, fix?, action?, scope,
field?, ref?, incident?, chain[]}`. `scope` is `inline` (where the failure
belongs), `screen` (the one banner: the server not answering) or `field` (one
line under an input, no why or Details). `field` names the input, `ref` the
resource (the book that is already on the shelf). Rows that keep a failure
(a book, a question, an Ask turn, an assignment read) carry the same
`error`; a failed model call carries `errorId`.

**Composition.** `errs.Resolve` reads the chain of a returned error: the
**what** comes from the outermost catalog error, the **why**, **fix** and
**action** from the deepest one that has them, so the fix lives where the
cause is known (`import.failed` wrapping `key.out_of_credit` says "Couldn't
prepare Calculus. Your account is out of credit. Add credit, then try
again."). A chain with no catalog error is `internal.unexpected`. A field
error is shown as its what alone.

**Ownership.** An entry lives in the package that detects the cause, as an
unexported var in that package's `errors.go` (so `unused` flags a dead one).
A cause two packages raise belongs to the lower one, and the others wrap it:
`llm` owns `key.*`, `model.*` and `embed.*`; `errs` owns `internal.*`,
`request.*` and `book.not_found`; `httpx` owns the upload entries.

**Adding an error** is five lines:

1. In the package's `errors.go`: `var x = errs.Define(errs.Entry{ID: "area.cause", What: "...", Why: "...", Fix: "...", Action: errs.ActionRetry, Status: 422})`.
2. Raise it: `return x.New("name", v)` (params fill `{name}` in the text), or `x.Wrap(err)` to keep the cause in the chain.
3. Wrap what comes from `database/sql`, `os` or `encoding` in `errs.Database`, `errs.Disk` or `errs.Data` before it leaves the package (wrapcheck enforces it).
4. If the package has no `errors.go` yet, import it in `tools/errcatalog/main.go` (a test fails until it is).
5. `make gen` rewrites `design/errors.md` and `web/src/api/gen/errors.ts`; nothing is copied by hand into the web app.

Every entry's sentences end in a period and hold no em dash; a test checks.

**Reporting.** `httpx.H` (and so `Reply`, `Send`, `Take`, `Act`) answers a
returned error through `errs.Report`: it resolves it, gives it a six-character
incident id, writes one structured slog line with the whole chain and every Go
error text, and keeps it in the errors table (`internal/errlog`, never keys,
prompts or answers). `GET /api/errors` lists them grouped by id and
`DELETE /api/errors` clears them; Settings, Errors shows them. Field errors are
the student's typing, not failures: they are answered and not kept. A job that
fails reports the same way and stores the error on its row as ids and params
(`errs.Stored`), so a row shows the catalog's current words.

**Lint.** wrapcheck and errorlint are on. A handler passed to `httpx.H`,
`Reply`, `Send`, `Take` or `Act` returns no `fmt.Errorf` or `errors.New` as it
is: that is a Go test (`tools/errcatalog/handlers_test.go`), not a golangci-lint
plugin, since a plugin means building a custom golangci-lint binary for one
syntactic rule.

## Live updates

One stream: `GET /api/events` (SSE). Events are small and typed, and
each names what changed so the client can patch or invalidate exactly
those queries:

| Event                       | Carries                                                                           | Client does                                   |
| --------------------------- | --------------------------------------------------------------------------------- | --------------------------------------------- |
| `book.changed`              | the book (state: queued, preparing {phase, done?, total?}, ready, failed {error}) | patch the book                                |
| `book.removed`              | id                                                                                | drop it                                       |
| `homework.changed`          | the set's summary                                                                 | patch the set                                 |
| `homework.removed`          | id, bookId                                                                        | drop it                                       |
| `question.changed`          | the question, with its `rev`                                                      | patch the question                            |
| `question.removed`          | id, homeworkId                                                                    | drop it                                       |
| `assignment.changed`        | the assignment read (reading, ready to review, failed)                            | patch the read                                |
| `assignment.removed`        | id, bookId                                                                        | drop it                                       |
| `turn.changed`              | the turn, with the blocks saved so far                                            | patch the turn                                |
| `turn.block.start`          | turnId, type                                                                      | that block's skeleton                         |
| `turn.block.text`           | turnId, runs                                                                      | append to the open text block                 |
| `turn.block.repairing`      | turnId, type                                                                      | "Tidying"                                     |
| `turn.block` / `.failed`    | turnId, block                                                                     | replace the skeleton (`.failed`: a raw block) |
| `turns.cleared`             | bookId                                                                            | empty the conversation                        |
| `memory.saved` / `.removed` | the memory / id                                                                   | patch the menu                                |
| `reset`                     | nothing                                                                           | refetch everything                            |

`reset` is the bus's own: it is sent to a client that reconnects with an
id the ring no longer holds, or one this run of the server never issued.

Every event has a monotonic id. The server keeps a ring buffer, so a
reconnect with `Last-Event-ID` replays what was missed; if the gap is
older than the buffer, the client invalidates everything.

**An older copy never wins** (2026-09-24). A request's reply is a
snapshot, and it can land after a newer event has applied. Books and
turns carry `updatedAt` and the cache keeps the newer copy. Questions
carry a **`rev`** that every change bumps, a database trigger rather
than each write, so none can forget; the cache keeps the higher rev,
which holds within a state too (a reveal drawn at once survives a
stale event from before it). A question's `updatedAt` stays when its
state began, for the waiting lines. A new turn's first event goes
out before its job can start, so nothing streams into a turn the page
doesn't hold yet; new questions are said the same way, before the queue
is woken, and the reply to adding them is the questions as added.

**Ask turns are jobs.** Leaving the workspace or reloading does not stop
an answer: coming back fetches the turn mid-flight and the stream carries
on. Stop is an explicit call.

## Jobs

On `backend` the job queue is gone from the app (track 3 of
`ideas/backend-courses.md`): the step runner below replaces it, and the queue
survives only as `internal/oldwork/oldworktest` for the old features' tests. What
follows is the queue as it was.

A small durable queue, with no notion of UI "tasks". A job has a kind, a
lane, a subject id, a state (`queued`, `running`, `done`, `failed`,
`cancelled`), a payload and an error. Features register a handler per
kind and publish their own domain events; the queue publishes nothing to
the UI.

| Lane       | Concurrency     | Why                                                                                                                      |
| ---------- | --------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `import`   | 1               | One at a time: every book examined first, then digital books ahead of scans (below). The UI shows "Queued" for the rest. |
| `question` | 2               | Two homework steps at once, finds and readings before guides (below). A constant, not a setting.                         |
| `turn`     | 8, one per book | Many books may be answering at once; each book answers one question at a time (the job's key is the book).               |

**Finds go first** (2026-09-24). A question is up to three jobs in the
`question` lane: `locate`, which finds it and queues its next step in
the same write; `read`, for a question with figures, which reads them
into words and queues the guide; then `guide`. A job carries a
priority, and a lane starts its highest first, oldest first among
equals; finds and readings run at 1. So a free slot always takes a
question still to be found or read before a guide: a set is found, and
its worksheet whole, first, its readings are there to check while its
guides wait, and a question added later is found in the next free
slot, ahead of guides already queued. A running
guide is never interrupted (its kind isn't resumable), so one may start
beside the last find once no find is waiting.

**A scan steps aside** (2026-09-24). An import is two jobs in the
`import` lane: `examine` at priority 2, which learns the title, the page
count and whether the book is digital or scanned, and queues `prepare`
in the same write: at 1 for a digital book, 0 for a scan. `prepare`
(reading a scan's pages, the contents, search) is **resumable**: it
saves every page and batch as it goes, so when a higher job waits, the
queue interrupts it (its context cancelled, as a shutdown does) and it
goes back to `queued` with its age, losing at most the page it was on.
A digital book added while a scan is being read is ready in minutes;
the scan carries on after it. Homework and Ask jobs are not resumable.

Cancel cancels the handler's context. On restart, `running` goes back to
`queued`. Retry re-enqueues with the same payload. Import's Stop leaves
the book `failed` with "Stopped", per the import spec; Dismiss deletes it.

## The new backend (on `backend`, being built)

The rewrite of `ideas/backend-courses.md`, track by track; this section grows with
it, and replaces the rest of this file at the cut-over (track 9).

- **The store** (`internal/store`, `store.db` beside `pset.db`): one baseline
  schema. Triggers log every change of a logged table into `changes`; a write
  outside `Store.Write` is refused. `Write(ctx, actor, action, fn)` is one
  transaction, by the student (with the action's id) or by PSet. Undo writes an
  action's before values back; undoing an undo is redo. The daily purge drops
  what was removed or changed more than a week ago.
- **Steps** (`internal/runner`): every piece of background work, one row per
  subject and step name in `steps`, its model calls in `calls`. See the
  package's README.
- **Actions** (`internal/action`): everything a student can do, declared once by
  the package that owns it (`action.Add`), with its key, the conditions it
  needs, whether it can be undone and whether it costs. `internal/backend`
  assembles every feature and its actions. Generated to
  `web/src/api/gen/actions.ts` and `design/actions.md` by `tools/actioncatalog`.
  An action writes once, through `do.Write`; one that can't be undone writes as
  PSet, outside the chain Ctrl+Z walks. The `actions` table records which entry
  each run was and what it acted on, so Undo can say what it took back.

```
GET  /api/actions             every action, sorted by id: the palette's list
POST /api/actions/{action}        run it; body is its typed input
                              -> {action?, kind?, id?, seq}; action is what Undo takes
POST /api/undo                {action} or {newest: true} -> {action, undo, entry, said, kind, id, seq}
                              newest: Ctrl+Z, the newest not undone (never an empty action);
                              action = a previous undo's id: redo
GET  /api/courses             the courses not removed, in the order added
GET  /api/courses/{id}        one course
POST /api/uploads             multipart, field file -> {id, name}: a PDF staged for
                              material.add, kept a day
GET  /api/courses/{id}/materials   the course's materials not removed, with their steps
GET  /api/materials/{id}      one material, removed or not (a set may still use it)
GET  /api/materials/{id}/contents  its current version's contents as a tree of headings
GET  /api/versions/{id}/pages/{n}/image?w=   a page of a version (current or not) as a
                              JPEG, cached for good: a version never changes
GET  /api/courses/{id}/sets   a course's sets, due soonest first, undated last
GET  /api/courses/{id}/memories   how the student wants answers in it, newest first
GET  /api/courses/{id}/turns   the course's conversation with Ask, oldest first
GET  /api/turns/{id}          one question: what it was about, its pictures, the tools
                              used, what was remembered, its step
POST /api/images              multipart, field file -> {id, ratio}: a picture for a
                              question not sent yet (kept a day unless it is)
GET  /api/images/{id}         it, as a JPEG
GET  /api/sets                every course's sets not turned in, for Home
GET  /api/sets/{id}           a set's detail: its questions in order, their finds
                              and their figures' readings
GET  /api/finds/{id}/figures/{n}
                              a find's figure n (from 0), cropped from its page
                              (a JPEG; an earlier problem's find crops from where
                              that problem was found)
GET  /api/sets/{id}/worksheet the set as a PDF to print, a problem a sheet
GET  /api/documents/{id}      a guide or an Ask answer: its blocks so far, its state,
                              which blocks were corrected
GET  /api/changes             the store's change stream (server-sent events): every
                              change after ?after= or Last-Event-ID, then each as it
                              is logged, and the unlogged events while connected.
                              /api/events from the cut-over
GET  /api/conditions          every condition as kept, checking nothing: what the
                              page greys buttons by; changes arrive on the stream
GET  /api/health              every condition, in condition.All's order, checked
                              where PSet can check it: {condition, name, detail}
POST /api/time                a stretch of study {id, courseId, kind, started, ended,
                              questionId?}: the same id again only moves its end on
GET  /api/time?since=         the week's minutes by kind and by course
GET  /api/courses/{id}/spend  what the model calls cost, by model: a course's,
GET  /api/materials/{id}/spend   a material's import, a set's (its problems'
GET  /api/sets/{id}/spend        included)
GET  /api/incidents           Settings' list: open, then resolved in the last week
GET  /api/incidents/{id}      its trace: the incident, its step, the step's model
                              calls and the changes to its subject around it
POST /api/incidents           the page's own failure {chain, links, detail, route, ...}
                              -> the incident it became
POST /api/dev/force           dev builds only (make dev): {step, error, times}, the
                              next runs of a step fail with that catalog error
GET  /api/places?owner=kind:id&owner=...   the places of those things, read once
                              by a tab as it opens
PUT  /api/places              a place {ownerKind, ownerId, kind, tabId?, ...its
                              fields} -> the place kept
DELETE /api/places/{id}       a draft sent: the place emptied, purged later
```

- **Health** (`internal/health`): the PDF and scan readers, the data folder, the
  store's database and Ollama's search model are checked at start and each time
  Settings opens, and kept as conditions through the runner (`Holds`, `Lacks`): an
  action that needs a missing one is refused before the student tries. The key,
  credit, provider and disk space are learned from calls and writes. While steps
  wait on credit or the provider, the runner lets the oldest of them try every five
  minutes (`probe`), so an outage ends by itself; one step is let try eight times
  (about twenty hours), each wait twice the last, as it may be failing for its own
  sake, and being let run by another step's working call counts as one and is spaced (up to
  half an hour), so a short burst of trouble doesn't use them up. Each fix PSet
  can make is an action: `health.make_data_folder`, `health.get_embeddings`. An
  action refused for a missing condition (`action.blocked`) carries them as fields of
  its view (`condition`, `fixAction`), so the page can offer the fix and watch the
  condition. The key
  and the student's name are in the store's `settings` table (not logged).

- **Work** (`internal/work`, track 5a): sets and questions on the store, every
  change an action: `set.add`, `set.rename`, `set.due`, `set.turn_in`, `set.remove`;
  `question.add` (drafts at the end; a textbook reference listing several problems
  becomes one each, in the oldest textbook's numbering, carrying the professor's
  notes), `question.done`, `question.reveal`, `question.notes`, `question.move`,
  `question.remove`. A question says whether it is looked up (`find`) and the page
  the student pointed to (`pinPage`). A removed question keeps its position, so
  undoing it puts it back where it was and a new question never lands on it. The
  old homework's rules and words are kept (titles, dates, caps, notes); its pure
  reference and notes parsing is copied, until the cut-over deletes the old.

- **Finds** (`internal/work/find.go`, track 5b): a looked-up question's `find` step
  starts in the write that adds it (`question.add`, `read.import`). It tries, in
  order: text naming an earlier set ("HW 3 #4", "problem 4 of homework 3") is that
  set's problem, by its label or its place (a title naming the number as the set's,
  "HW 3", wins over one where it is just a number); the course's textbooks, the one
  this set's other problems were found in first, then the others oldest first (a
  reference only where the book's numbering places it; an unplaceable one is first
  rewritten by the model in the book's form); a label no textbook had is the newest
  earlier set's problem with it; the three newest earlier sets' sheets, searched,
  never the set's own. "Earlier" is a set added before this one, so two sets never
  point at each other. A pinned page is looked at in the first textbook only, and
  nothing else is tried. The two rules call no model. While a textbook is still
  being read in, or an earlier problem it names is still being found, the step
  waits and looks again (`runner.Later`: no try counted, no failure said), also
  when what it waits for is itself waiting on the key, credit or the provider. A
  reference no textbook places also waits for any material still being read in that
  may turn out a textbook (known once its numbering is read);
  an earlier problem looked up and not found is not built on. A find that fails
  leaves the problem with no find and no reading (one the student corrected
  stays): what an earlier text or pin led to is not shown for it. The looking
  is the old finder's own ladder, exported from `internal/homework` (`craft.go`)
  with its model calls keyed to the step, over material versions served as books
  (`material.Service.Books`). A find is on a version (`versionId`) or an earlier
  question (`earlierId`, its statement and figures copied), with its printed
  label, its box and figures; nothing found fails the step as `work.not_found`
  (cant), saying how to point it out. A question's find is read with its set's
  detail. Not yet: two textbooks that both place a reference show both for the
  student to pick (D11); the step takes the first that finds it.

- **Readings** (`internal/work/figures.go`, track 5b): after a find, a question's
  `figures` step reads its figures as the old guide did, three quick Reader
  readings settled into one, the points they disagreed on kept as doubts for the
  student to check. A find on an earlier problem is followed to where that problem
  was found. A reading that fails leaves none (only a help: the guide reads the
  figures itself), and one the student corrected is never written over. Found
  again, a problem is read again (the step's input is its find).

- **Documents** (`internal/document`, track 5c): a question's guide and a turn's
  answer are one kind of row, one per owner, which goes with its owner (hidden
  while it is removed, purged after it). Writers of both use `document.Writer`:
  it feeds the reply to `internal/doc`'s parser, sends each block as it is
  written (`document.block.*`, unlogged, only pages connected see them) and saves
  the document at each finished block, as PSet, so the log carries it too. A
  save is per block, never per word, which is what a page that missed the stream
  reads. A block event at an index ends the document there: what the page holds
  from that index on is from an earlier try. When one is
  written again, the blocks already saved stay, and nothing new is sent, until the
  new document has a whole block that could be read (not one kept as its source),
  and a round given up, or an end before that, leaves or puts back what was there.
  A whole document being replaced stays on the row (`previous`) until the new one is
  done, so a rewrite that fails, in that run or one after PSet closed or died part
  way, puts it back.
  Its model rounds are saved with it until it is done, never sent to the page.

- **Ask** (`internal/turn`, track 6; the name `ask` is the old package's until the
  cut-over): one conversation per course. A question (`ask.send`) makes a turn, its
  answer's document and its one step, `answer`, in one write; while one is being
  answered another is refused (`turn.still_answering`), nothing queues. The step is
  the old tutor's loop, prompt and model unchanged (`internal/agent`, exported from
  `internal/ask/craft.go`), its reply going through `document.Writer`; it has its own
  limit on the runner, so it never waits behind guides. It always starts from the
  question: closing PSet part way writes it again. What an earlier run wrote (its
  blocks, its tools' lines, its book) stands until the new run's first block replaces
  it, so a try that fails at once loses nothing.
  - The prompt has one textbook, cited as `[p. N]`: the one the problem asked about
    was found in, else the last question's, else the course's main one, kept on the
    turn as `versionId`, which its citations are pages of. When the course has other
    materials the prompt also lists them, with two tools more
    (`search_materials`, `read_material`: text only, named in words, never cited). A
    course with one textbook sends exactly the old prompt and tools.
  - `tools` keeps each tool's line and how many blocks were written before it
    (`after`); the one running is the step's activity. `remembered` keeps what Ask
    saved, corrected or forgot and the action that did, for its Undo.
  - Stop (`ask.stop`) keeps what was written: the step and the document are both
    `stopped`, with no incident. A failure keeps it too, with one. Try again
    (`ask.retry`) writes either over from the start.
  - Clear (`ask.clear`) removes the conversation's turns as one undoable action; the
    answer being written pauses, and Undo has it written again. Memories stay.
  - Pictures are kept in the store as upright JPEGs at most 2000 px a side
    (`images`, unlogged, gone with their turn). The model sees a question's own; later
    questions are only told there was one.

- **Editing a problem** (`question.edit`, track 5b): its text, whether it is
  looked up or written out, and the page the student pins it to. The find's input
  is those columns, so the edit finds it again with no step started by hand
  (`Runner.Touched`); a problem written out drops its find and reading. Every
  question has its steps from the start, a written-out one's ending at once, so an
  edit never starts a step Undo couldn't take back. A reference must name one
  problem. A find or any other failed step runs again when what it failed on
  changes (`Runner.Changed`), also when it changed during the run that failed; one
  waiting on a key keeps waiting. Notes the student wrote stay unless the new text
  carries its own. The dropped
  find is hidden, not deleted, so until its problem is purged it still keeps the
  material version it points into; and a later set's problem that was built on it
  keeps the statement it copied until it is found again itself.

- **Guides** (`internal/work/guide.go`, track 5c): the question's `guide` step, the
  old writer word for word (`homework.WriteGuide`), into its document. It is lazy:
  after each action or undo, the first three problems not done of the set it
  touched have theirs asked for, unless the set is turned in; `question.guide`
  (opening a problem) asks for any other, ahead of those. It goes out of date when
  the problem's text, label, notes, place (its find's page, or the student's boxes)
  or a corrected reading changes; nothing is spent until `question.guide` with `rewrite`,
  and Undo brings it back in date. A reading PSet made is not part of that: it
  follows from the find, and the writer may have it made again as it writes
  (`check_reading`). It reads the version the problem was found in, else the
  course's first textbook, else nothing but the problem. Cut short by a restart, it
  carries on from its last tool round, unless the problem changed since. A rewrite
  that fails puts the whole guide it was to replace back. A guide never waits behind
  a find or reading that failed: it goes back to not asked or out of date, Rewrite
  says to fix that first, and once the problem is found the guides due are asked for.
  A changed preference is for the guides written from then on.
- **The check** (`check` step): the guide asks for it as it starts, so the Checker's
  own solve runs beside the writing. Once the guide is written its final answers
  are compared. Where they differ the guide is written again once, off the page,
  and takes the old one's place whole; `corrected` names the blocks that changed in
  the parts whose answer changed, of the help the student had opened. A check
  whose rewrite had the figures read again solves the problem once more from that
  reading before it compares. A guide written again meanwhile is never written over,
  or called checked: the check starts over on that one. A done guide's check is done
  on the same inputs, on its way, or failed: the runner keeps it so
  (`Handler.With`), and a failed one is only tried again by the student, or with a
  new guide.
  A check that can't run fails its step (`work.check_failed`) and leaves the guide.
  Checks have a limit of their own, since they mostly wait. A guide the runner
  tries again by itself does not ask for its check again until it is done, so a
  guide that keeps failing pays for one solve, not one a try.
- **Correcting a reading** (`reading.correct`): the student's lines in place of
  PSet's, undoable. No figures step writes over them, and the guide takes them as
  the problem.

- **Boxing by hand** (`internal/work/box.go`, track 5b): the student draws boxes on
  a version's pages, around a problem's words and figures, to show where one is
  (`question.point_out`) or to add one (`question.box`). The boxes are the student's
  and live on the question (`boxed_version_id`, `boxes`), as a pinned page does; the
  find stays PSet's, read off them by one Reader call and never searched for. So
  Undo takes back only the question's own values and the find follows from its
  input. Editing the problem drops the boxes and looks it up. A problem added by
  boxing has no text or label of its own: the page shows its find's.

- **Worksheet** (`internal/work/worksheet.go`, track 5b): the old printable
  worksheet, a Letter sheet a problem with room to work: a problem found is its
  words cropped from the page (its boxes) with its figures, one on an earlier
  problem cropped from where that one was found; one not found is its statement,
  else the student's words, marked "Not found in your materials yet" when it was
  to be looked up. One that can't be cropped (its material gone, a page that won't
  render) prints as its words, so the rest still prints. Nothing revealed. Made on
  each request, not kept.

- **Ranking** (`internal/work/rank.go`, track 5b): a set's one step, `rank`,
  started when the set is added. It waits while any of its problems is still
  being found (`runner.Later`), then scores each problem still there 1 to 5
  against the others with the old ranking: one cheap Reader call over the set,
  else (an answer that doesn't check out) the guess from each one's length,
  parts and figures. A problem alone is a 3, with no call. A call that can't be
  made for now (credit, the provider) waits like any step's, never kept as a
  guess. Its input is the set's problems, their notes and their finds, so a
  problem added, removed, brought back by Undo or found again ranks the set
  again (`Runner.Touched`). The score is the question's `difficulty`, 0 until ranked; a set
  made before ranking landed has no rank step.

- **Memory** (`internal/remember`, track 6): how the student wants answers, a
  sentence or two per memory, on a course. `memory.add`, `memory.edit` and
  `memory.remove` are the student's; `memory.keep` takes one Ask saved off the
  list's New side (`kept`), and editing it does too. Ask saves through the catalog
  as well (`memory.save`, C4 of the actions grill; `Internal`, so the page neither
  lists it nor can run it), so its row's Undo takes back what it did, a correction
  (`replaces`) included, until the student keeps or edits that memory: then Undo
  that first, as for any two changes to one thing. A corrected memory counts as the
  newest. A memory from Ask names
  its question (`turnId`) while that is there. A sentence the course already has
  (case, spacing and end punctuation aside; symbols count, "Use C" is not "Use C++") is refused under the field; Ask is told it
  is already remembered. A New memory is followed at once: New only marks it for a
  look. Prompts take all of the student's own, then Ask's, newest first, while the whole list is under 60 memories and 4,000 bytes: `Preferences(ctx, courseID)`, or `Notebook(courseID)` as the
  model's loop reads and writes them (`agent.Memory`). The old `internal/memory`
  stays for the old screens until the cut-over. `GET /api/courses/{id}/memories`
  is newest first.

- **Time spent** (`internal/study`): the old activity on courses, in the store's
  `study` table (not logged; it goes with its course). Overlapping stretches count
  once; a removed course's time is left out. `time.clear` forgets it all (not
  undoable). Questions and sets worked come with track 5.

- **Spend** (`internal/spend`): the store's `calls`, through the steps that made
  them, grouped by the model that answered (the one asked for when none did), the
  most tokens first, with failed and uncounted calls. A thing purged takes its calls.

- **Incidents** (`internal/incident`): failures from steps (the runner), requests
  (errs' recorder: a 5xx is kept, your input and refusals are not) and the page,
  in the one `incidents` table, the same cause on the same subject counted again.
  `incident.try_again` reruns a step's own failure or heals the condition one waits
  on; `incident.dismiss` puts one away, and can be undone. A failed request is told
  the id it was kept under, which is the open incident's when it was counted
  again: the same error on the same route, action and subject (actions share one
  route, so the action is part of it). Its kind and what clears it are the innermost
  entry's that has one, as `errs.KindOf`. A request names no subject yet (httpx
  reports the route and the action), so its course and set are empty; when a request
  does name one, they come from the subject's last change. An old job's failure
  names a book, which no subject can, so it has none and is never counted on another.
  Settings' list leaves out each incident's detail; the trace has it. Known gaps:
  undoing a dismiss after the same failure came back leaves two open incidents for
  one cause; every repeat updates its incident, which is a change on the stream, so
  a page that reloads a failing read on each change would loop (track 8 must not). The old `errlog` list keeps its routes
  for the old screens but takes no new failures.

- **Materials** (`internal/material`): `material.add` takes a staged upload into a
  course (refused when the course has the same file) and starts its five steps:
  examine (metadata, text layer, digital or scanned; a digital material's pages),
  read pages (a scan, page by page, resuming; a page the reader chokes on fails the
  step with the list, and Try again reads only those), contents (the title from its
  first pages unless the student renamed it, then the outline, the printed contents
  or picked headings), numbering (page runs, how it numbers problems; a material
  that numbers its problems goes under Textbooks, any other under Materials, until
  the student moves it with `material.textbook {id, textbook}`; a course may have
  several textbooks: ideas/dependencies-grill.md, D8 and D9), and search
  (a vector per page from the local Ollama; without it, words alone). Their craft is
  the old import's, called through `internal/library/craft.go`. Removing a material
  pauses its import; undoing the removal resumes it.

  **A material is the stable thing; each file is a version** (2026-12-02,
  ideas/material-sources-grill.md, D7). A version holds the file and everything
  read from it (pages, contents, search, page facts, numbering) and never changes;
  the material holds what the student sees and sets (title, textbook, the sheet
  links) and names its current version (`versionId`). The five steps run on the
  version. `material.version {id, uploadId}` ("Upload a new version") adds a
  version and moves the material to it in one undoable action: the version it
  replaces is marked removed, so its steps pause, and it is kept, with its pages and
  file, while anything (a find) is on it; Undo moves the material back. The same
  file as the current version changes nothing, and a file that is already another
  material in the course is refused, as adding it twice is. What the import finds
  (the title read off the pages, whether it is a textbook) is the version's; the
  material keeps only the student's own rename and shelf, and shows those once set,
  else its version's (`store.MaterialTitle`, `MaterialTextbook`), so Undo of a new
  version is exact. A new version starts with the shelf and numbering of the one
  it replaces, until its own detection runs: a textbook stays one, with its
  numbering, while a new version is read in, and if its detection fails. Page
  images are served by
  version, so an old find keeps showing the page it was found on. Files live in
  `materials/<version id>.pdf`; a daily sweep drops those the purge took and
  uploads past a day.

- **Places** (`internal/place`): where the student was, how they laid it out and
  what they had not sent, one per owner, kind and tab, by the rule in
  `ideas/actions-conditions-place-grill.md`. A tab's spot in a material is also
  the material's last spot; sides without a tab empty that tab's spot and zoom.
  Logged (as PSet, without values) so a new tab finds them, but no action: Ctrl+Z
  never moves the student back. A change says only the place's id, course and set,
  and a tab reads places only as it opens (C6): it does not follow them. An empty draft clears its
  place; a spot written after its tab closed keeps only the material's last; limits
  on tabs, ids, text and pages keep a page bug from filling the store. Open: a
  course has one layout, so two browser tabs on one course share it and the last
  to write wins (C6 says each goes its own way). An emptied place reads as none and the purge takes it, as it takes
  a place whose owner is gone.

An action is refused before it runs when a condition it needs does not hold
(`action.blocked`, with the condition's own why and fix). A catalog test runs
every undoable action in a fresh world with its declared `Try` input, undoes it,
redoes it, and compares every logged table each time.

## The document (structured guides)

Ask answers and homework guides are one format: a document of typed
blocks that the server checks, repairs and stores, and the UI draws
without parsing anything. Package `internal/doc`, whose README owns the
block types, how text is split into runs, streaming, the checks, repair,
plots, storage and the prompt. Two rules cross features: **nothing renders
red and nothing is dropped** (a block or math that can't be made valid is
kept and shown muted, as its source), and the guide prompt is the one
tested against the real model, static part first so the endpoint's cache
holds the long prefix.

## Finding and reading a problem

Package `internal/homework`, whose README owns it: a question is read as
the book problems it names, in the book's own numbering, and looked for
only where it can be; its figures are read out three times and settled
before the guide is written, and the guide works from that reading.
The evidence for the choices is in "Models" below.

## Models

PSet picks its models; the student saves an OpenRouter key and Settings
says which model does which job (2026-09-29). Each job went to the model
that did it best when they were run side by side, on the circuits book
and the probability book, through the eval key:

- **Finder**, `perceptron/perceptron-mk1.5`, with GLM-5.3-Flash behind it.
  On three pages of 23 problems, graded against the ink of each figure
  and statement: every figure boxed right, and 17 statements of 23, in
  2 s for $0.0005 a page. DeepSeek, the model before, got 7 figures and
  3 statements right as PSet used it; GLM 22 and 22 once snapped, in 7 s. Its boxes fit to the page's blocks
  (`pdf.SnapToBlocks`), which is most of any model's accuracy. Asked to
  think, it did far worse, so it's asked plain. Its words are less clean
  (the problem's number left in, math not always in `$`), so it writes
  none: it finds, and the Reader writes.

  **Its figures are checked** (2026-09-29), after the Reader has written
  the problem out. On the differential equations book the Finder boxed a
  figure on the problem's page for a problem whose figure is on another
  (7.1 #16's is three pages back), gave a problem its neighbour's figure,
  and once boxed the words "Figure 7.1.4" in the text. So a box too small
  to be a figure goes, the Reader reads each boxed figure's own caption,
  and one the problem doesn't name as "Figure N" goes (a run's "Figures
  1.1.5 through 1.1.10" doesn't count). A figure the problem names that
  wasn't boxed is looked for by the Finder on the problem's page, the
  pages whose text mentions it and the three either side, and kept when
  its caption says it's the one: it's stored with its own page. A problem
  that names no figure keeps what was boxed. A Finder reply that doesn't
  parse is tried once more with its brackets balanced, and a find whose
  number isn't the one asked for (a page that only said "See Problem
  14") isn't taken.

  **Snapping by rows** (2026-09-29): a block the box only partly holds is
  taken row band by row band. On the dense pages one block held the end
  of one problem and the start of the next, or a problem's last lines and
  the top of its figure. Problem text boxes went from 13 to 16 of 30 for
  the Finder there, and 6 to 14 of 15 for GLM; the circuits book's stayed
  as they were.

  **A problem's words are boxed from where it starts** (2026-09-29). The
  Finder's JSON box for them was its weak spot: 16 of 30 on the
  differential equations book's dense pages, where it boxed another
  problem or the first two lines of a long one. Asked in its own boxing
  mode (`<hint>BOX</hint>`) for every problem on the page, it finds where
  each starts far more surely; `pdf.TextExtent` then follows the ink down
  the problem's column (split at the page's gutter) until the next
  problem's start, one of its figures, or a gap wider than any inside a
  problem. Offline that boxed 24 of 30 there and 132 of 138 on the
  circuits book (17 of 23 before); in the app, 10 of 13 across both.
  Only "Problem N" labels count, on a box or its collection: it also
  boxes equations ("Equation (19)"), and on one page it put one label on
  many boxes. When it doesn't box the problem's start, the find's own
  box stands. It's one more call, $0.001 to $0.002 and 3 to 7 s. OCR was
  tried first as the anchor, and Tesseract read the direction fields of
  a scanned page as text and lost the problem numbers around them.

- **Reader**, `google/gemini-3.8-flash`, with Luna behind it
  (2026-10-08). It writes out each found problem, and reads the figures,
  three times and then settled. On 22 hard problems, 11 from the scanned
  differential equations book and 11 circuits, two runs each: every
  write-out right (44 of 44; Luna 38, Haiku 5.5 37) and 27 figures of 28
  (Luna 24, Haiku 26). Luna's misses repeated run after run: 4.71's
  120v_o read as 12v_o all three times, Figure 7.6.6's capacitor arrow
  backwards twice. A misread that every reading shares gets past the
  settling, so a Reader that misses at random is worth more than its
  count. It costs about 8 times Luna, $0.0016 a write-out and $0.019 a
  figure: a set of 10 problems with 5 figures reads for about $0.11.
  It once wrote displayed math as a bare `\begin{align*}`, 1 in 44.

  **Before** (2026-09-29): `openai/gpt-6-luna`, with GLM-5.3-Flash behind
  it. Thirteen circuits read into netlists and graded by solving them: 13
  right of 13, then 16 of 16, at $0.0004 a reading; DeepSeek got 11 and 36
  of 39, at nine times the price.

  **Writing a problem out** (2026-09-29) keeps what the tutor needs and
  nothing else. The book's part letters as printed: a part a. that is
  only a lead-in is still a. A problem in a run ("In each of Problems 11
  through 16, identify the equation…") opens with the run's shared text
  and what's printed with it, the a to j list to choose from included.
  A heading and its paragraph, figure and equation numbers as printed.
  Its own number, and a mark by it (the asterisk of a hard one), left
  out; the figures never described, since they're read on their own.
  Twelve problems from both books, the differential equations book's
  shared lists, a lead-in part and a run's intro among them, came out
  right; before, two in six lost what they needed.

- **Writer**, `anthropic/claude-haiku-5.5`, with DeepSeek behind it
  (2026-10-08). On the same 22 hard problems, every Writer starting from
  the same readings: Haiku 20 right, $0.0075 a guide, 26 s (slowest 66 s);
  Gemini 3.8 Flash 20, $0.12, 117 s; DeepSeek 18, $0.021, 32 s (slowest
  278 s). Haiku teaches more plainly: 14 citations of the book across the
  22, DeepSeek 49, Gemini 71. It needs its signed reasoning back between
  tool rounds (OpenRouter's `reasoning_details`): without it, it lost its
  plan and got 14. Sonnet 5.5 wasn't tried: 20 times Haiku's price.

  **Before** (2026-09-29): `deepseek/deepseek-v4.1-flash`. Six guides
  each: DeepSeek 5 right, 5 s to 2.5 min, $0.14; Luna 5 right, 20 s to 2
  min, $0.04; GLM 6 right but 4 to 13 minutes, $0.13. DeepSeek's taught
  best: the book's theorems cited, notes where a student trips, checks.

- **Checker**, `google/gemini-3.8-flash`, with Luna behind it
  (2026-10-08). The Writer's mistakes vary run to run (Haiku got 18 to
  20 of the same 22 right), so each guide's final answers are checked
  against an independent solve. On 66 hand-graded guides, a Gemini solve
  at medium effort compared by Haiku caught all 6 of the Writer's
  mistakes and both answers a misread figure had spoiled, and its 4
  differences on guides graded right were real mistakes in parts the
  grading had skipped (a Gibbs overshoot claimed for a continuous
  function, trajectories said to leave an axis they approach). Luna Pro
  as the solver also caught all 6, at a fifth of the price, but raised 4
  differences from its own mistakes; DeepSeek caught 5. In the app, on
  the 22: two first drafts caught and written right, every checked guide
  right, $0.010 a guide and about 17 s.

A self-reported confidence was tried on the readings and doesn't tell:
wrong readings claimed 88 to 96 out of 100, right ones 78 to 100. Three
readings that agree do: every circuit whose readings agreed was right,
and every one whose readings differed had a wrong one. So the settling
says where they differed (2026-09-29), and the student sees those points
to check (design/workspace.md, "The figure, as read"). Asked of three
Luna readings of 14 circuits, it named a point on 2: 4.72, where one
reading had the 2 A arrow backwards and another the 20 V's + on the wrong
end, both settled right, and 4.70, whose crossing has no dot. With one
reading changed on purpose, it named the change 6 times in 7, the
seventh a change that contradicted itself.

Three readings, not one, are why (2026-09-24, and still true with the
Reader): in PSet's prose, two of Luna's three single readings of 4.72
had a mistake. They add about $0.0012 and 7 s to a question with a
figure, $0.0015 for all four calls.

## Ask's agent loop

The Writer must take images (it looks at pages). Four tools, as few as
cover what a student needs:

| Tool           | Does                                                                                                                                                                                              |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `search_pages` | Hybrid full-text and vector search; returns pages and snippets.                                                                                                                                   |
| `read_page`    | The text of a page range, capped.                                                                                                                                                                 |
| `view_page`    | Puts a page image into the model's context: figures, tables, garbled text.                                                                                                                        |
| `compute`      | `mathx` evaluate or solve, so worked arithmetic is checked, not guessed. Takes a list of expressions in one call (2026-10-08): every model batched them, and DeepSeek's guides cost half as much. |

Each tool call is a step on the feed, in the present tense while it runs
and the past tense with its count when done. The "About" chip sends the
question's context with the turn.

## Settings and data

Settings live **in SQLite**, with everything else. Reset stops the
queue, closes the database, empties the data directory, and reopens a
fresh one: a fresh install. The API key is stored as plain text, as the
Settings screen already shows it.

**Page scans render on demand**, per width bucket, cached under the data
directory and served `immutable`. Zoom asks for a bigger bucket.

**The test library** (2026-10-08, `tools/testlib`; on the new store since
2026-12-25): a read-only snapshot of Jack's courses at
`~/.local/share/pset-test-library/`, kept outside the repo (the PDFs are his
textbooks). It holds every course with its materials, their pages and renders,
its three newest assignments with their problems, the newest four Ask questions,
and the model calls of what it holds, so usage dialogs and lines show; no
memories, activity, sheets being read, saved places, incidents, log or API key.
What it leaves out it marks removed long ago and hands to the store's own purge,
so nothing is left behind of what went. Steps that were not done are left stopped,
so a copy opened with a key calls no model until asked. A library with no courses
is refused. `make test-library` makes it from his
library, which it only reads; `make seed` copies it into `.dev/data` (PDFs and
renders hardlinked), and `try.sh start` does the same for an empty worktree.

**Updating itself** (2026-10-02, `internal/update`, `internal/releasesign`): on a
press of Check, `GET api.github.com/repos/jack-temko/pset/releases/latest`; on a
press of Update, the release's `SHA256SUMS` and `SHA256SUMS.sig`, then this
machine's tarball. The signature (Ed25519 over the checksum file, key built into
the program, private half a repository secret) is checked first, then the tarball
against the signed checksums, then the program is taken out of the tarball, run
once as `-version`, and renamed over the running file (the process keeps its old
copy). PSet then restarts as it does for Ctrl+C (running jobs back to queued) and
`exec`s the new program with `-open=false`. Before migrating an existing database
a new version copies it to `<data>/backups` (VACUUM INTO, newest three kept).

**Time spent is stretches of study** (2026-09-29, replacing heartbeats,
which counted only with input in the last two minutes: homework is
worked on paper, and the week came out short). While the workspace tab
is visible, the client keeps one stretch open for what the student last
touched, `reading` (the scan or rail), `asking` (the Ask tab) or
`homework` (the Homework tab), and a new one when that changes. It ends
when the tab hides or closes, or when there's been no click, key, wheel
or scroll for 20 minutes on homework, or 5 otherwise. The client names
each stretch with an id and saves it, `POST /api/study {id, bookId,
kind, started, ended}`, every half-minute and once more as it ends (a
keepalive request, so it outlives a closing tab); saving the same id
again only moves its end on. Every save puts the end no later than a
minute after the last input, so time with no input counts once the
student is back, and a stretch that ends for want of input ends a
minute after the last. The server clamps an end to its own clock and a
stretch to six hours. `/api/week?since=` sums them from the start of the
student's week, which the client sends because it knows the local
calendar; overlapping stretches (two tabs) count once. `DELETE
/api/study` forgets them all (Settings' Clear history); questions worked
come from homework and stay. The heartbeats already recorded became
stretches, back-to-back beats run together, the same minutes.

**Time per question** (2026-09-30, the homework redesign): a `homework`
stretch names the question that was open, `questionId`, when the
Homework tab is showing one (not the list, not the finish page), and
moving to another question starts a new stretch. A question's `seconds`
is the union of its stretches, an overlap once, sent on the question as
of the snapshot (a stretch being worked is saved every half-minute, so
it runs a little behind). Only `homework` time is for a question; the
week's totals are unchanged.

## Homework progress (2026-09-30, the homework redesign)

Three things the set's progress bar and time left rest on, all in
`internal/homework`:

- **Difficulty** (`rank.go`): one job per set, queued once no question is
  left to find (every question is found before any guide is written) and
  again when one is added or removed. One cheap call (the Reader) sees every
  statement and scores each 1 to 5 against the others; its answer is read
  strictly (every question once, whole numbers 1 to 5), else a heuristic from
  length, parts, figures and math stands in. It never fails a question.
  `difficulty` rides on the question. `rank_eval_test.go` runs the prompt on a
  real model when `PSET_EVAL_KEY` is set.
- **Time per question**: see "Time spent" above; `seconds` rides on the
  question.
- **The estimate** (`estimate.go`): seconds a point of difficulty took the
  student, from finished questions of a minute or more (at least two), times
  the difficulty left, less what a started question has had, never under a
  quarter of it. The range comes from how much their questions varied, how few
  finished and how few remain. `estimate`, `timed` and the list's `bar` ride on
  the set. `estimate_test.go` simulates timed sets and checks the error and that
  the truth falls in the range about nine times in ten; the client shows "about"
  only when the range is narrow.
- `attempts` and `failedAt` on a failed question: how many times it has been
  tried again, and when it last failed.

## Logging

`slog` to stderr. Every LLM request and response, with the model's
reasoning, is also appended to a rotating JSONL log in the data
directory, so a bad or slow walkthrough traces back to its exact prompt
and thinking. Reset wipes it.

## Tests

Light, independent, aimed at edge cases.

- **Unit, per package:** table-driven tests on pure logic. Page offset
  detection, roman labels, the locate ladder's rungs, reorder and caps,
  queue transitions, the block parser, schema validation, plot sampling.
- **HTTP integration, per feature:** `httptest` against the real router,
  a temp SQLite, the fake LLM and a tiny fixture PDF. One happy path and
  the key failure path per endpoint group, decoding into the wire types.

No real model in any test.

## Dev loop

`make dev` runs the Go server with reload on save, Vite with `/api`
proxied to it, and the TS generator on Go changes, so a wire change shows
in the editor at once.
