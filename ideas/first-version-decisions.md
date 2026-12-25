# First version: decisions to review

## Status

**In progress.** On 2026-12-02 Jack asked for the backend rewrite to be carried to a
first version without stopping to ask, "following best practices, via known patterns
of big companies and PSet's standards", and to keep the large decisions for the end,
where he can change any of them. This file is that list. Each entry says what was
decided, what it was weighed against, and what changing it would cost. Small calls
stay in the pull requests; this is only what he would want a say in.

Rules while this runs:

- Every PR still runs `make check`, gets reviewed (and second-reviewed when risky),
  and lands in `backend` squash-merged. A UI change still waits for Jack.
- A decision goes here when it changes what the student sees, what a model call
  costs, the shape of the data, or something hard to undo.
- A decision Jack already made in a grill is followed, not reopened here.

## Information

Newest last. Status per entry: **open** (waiting for Jack's look), **kept**, or
**changed** (with what to).

| #   | Date       | Where                  | Decision                                                                                                                                                                                                                                                                    | Weighed against                                                      | Cost to change                      | Status                                                                                    |
| --- | ---------- | ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- | ----------------------------------- | ----------------------------------------------------------------------------------------- |
| 1   | 2026-12-02 | #123 material versions | A renamed material's new versions are still named by the model (one Reader call, about $0.001), so undoing a rename shows the title read off the pages, not the file name                                                                                                   | Skipping the call when renamed, as the old import did                | One `if`                            | open                                                                                      |
| 2   | 2026-12-02 | #123 material versions | A new version starts with the shelf (Textbooks or Materials) and problem numbering of the version it replaces, until its own detection runs; if detection fails it keeps them                                                                                               | A look-back query over older versions (broke on undone, purged ones) | Small                               | open                                                                                      |
| 3   | 2026-12-02 | 5b finds               | When "3.12" places in two textbooks and the set has no earlier choice, the find runs in both and the student picks once for the set (D11), showing each book's problem text                                                                                                 | Asking first, by book title only (no extra model call)               | Small: skip the second find         | changed: for v1 the find takes the first textbook that finds it, the set's own first (#5) |
| 4   | 2026-12-02 | 5b finds               | A problem with no number to place is searched in the set's textbook first, then the course's other textbooks, then earlier sheets                                                                                                                                           | One pooled ranking over every textbook                               | Small                               | open                                                                                      |
| 5   | 2026-12-02 | 5b finds               | For v1, a reference two textbooks both place is looked for in the set's textbook first, then the others oldest first, and the first that finds it wins. The "show both, pick once" choice (D11) needs its own screen, so it waits                                           | Building D11's choice now, with UI                                   | Medium: a choice table and a screen | open                                                                                      |
| 6   | 2026-12-02 | 5b finds               | Earlier-problem rules: "HW 3 #4" matches a set whose title holds 3, newest first, then its problem labelled 4, else the 4th. A label no textbook found is the newest earlier set's problem with that label. Both copy the earlier statement and figures, with no model call | A model call to read the reference                                   | Small                               | open                                                                                      |
| 7   | 2026-12-02 | 5b finds               | A problem not found anywhere fails its step as "PSet can't" with one message naming everywhere it looked; the old finder's per-book "not found" goes to the log only                                                                                                        | Showing the last book's message                                      | One line                            | open                                                                                      |
| 8   | 2026-12-02 | 5b finds               | A problem not in the textbooks or an earlier set's problems is searched in the three newest earlier sheets only: each sheet is a full ladder of model calls                                                                                                                 | Every earlier sheet in the course                                    | One constant                        | open                                                                                      |
| 9   | 2026-12-02 | 5b finds, runner       | A find waits (looks again every 20 s, no try counted) while a course textbook is still being read in, and while an earlier problem it names is still being found, instead of failing "not found". New runner answer `runner.Later`                                          | Failing, and Try again by hand once the import is done               | Small                               | open                                                                                      |
