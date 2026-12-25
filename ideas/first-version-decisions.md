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

| # | Date | Where | Decision | Weighed against | Cost to change | Status |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | 2026-12-02 | #123 material versions | A renamed material's new versions are still named by the model (one Reader call, about $0.001), so undoing a rename shows the title read off the pages, not the file name | Skipping the call when renamed, as the old import did | One `if` | open |
| 2 | 2026-12-02 | #123 material versions | A new version starts with the shelf (Textbooks or Materials) and problem numbering of the version it replaces, until its own detection runs; if detection fails it keeps them | A look-back query over older versions (broke on undone, purged ones) | Small | open |
| 3 | 2026-12-02 | 5b finds | When "3.12" places in two textbooks and the set has no earlier choice, the find runs in both and the student picks once for the set (D11), showing each book's problem text | Asking first, by book title only (no extra model call) | Small: skip the second find | changed: for v1 the find takes the first textbook that finds it, the set's own first (#5) |
| 4 | 2026-12-02 | 5b finds | A problem with no number to place is searched in the set's textbook first, then the course's other textbooks, then earlier sheets | One pooled ranking over every textbook | Small | open |
| 5 | 2026-12-02 | 5b finds | For v1, a reference two textbooks both place is looked for in the set's textbook first, then the others oldest first, and the first that finds it wins. The "show both, pick once" choice (D11) needs its own screen, so it waits | Building D11's choice now, with UI | Medium: a choice table and a screen | open |
| 6 | 2026-12-02 | 5b finds | Earlier-problem rules: "HW 3 #4" matches a set whose title holds 3, newest first, then its problem labelled 4, else the 4th. A label no textbook found is the newest earlier set's problem with that label. Both copy the earlier statement and figures, with no model call | A model call to read the reference | Small | open |
| 7 | 2026-12-02 | 5b finds | A problem not found anywhere fails its step as "PSet can't" with one message naming everywhere it looked; the old finder's per-book "not found" goes to the log only | Showing the last book's message | One line | open |
| 8 | 2026-12-02 | 5b finds | A problem not in the textbooks or an earlier set's problems is searched in the three newest earlier sheets only: each sheet is a full ladder of model calls | Every earlier sheet in the course | One constant | open |
| 9 | 2026-12-02 | 5b finds, runner | A find waits (looks again every 20 s, no try counted) while a course textbook is still being read in, and while an earlier problem it names is still being found, instead of failing "not found". New runner answer `runner.Later` | Failing, and Try again by hand once the import is done | Small | open |
| 10 | 2026-12-02 | rank, runner | A set is re-ranked (one Reader call, about $0.001) whenever its problems change: one added, removed, brought back by Undo, a note edited, or a find found again. The runner and the action catalog look at each changed thing's owners through the dependency map (`Runner.Touched`) | Ranking once per set, as the old app did, or only on add/remove | Small: a narrower rank input | open |
| 11 | 2026-12-02 | rank | Without a key or credit, a set waits unranked (difficulty 0, the bar shares width evenly) instead of being ranked by the length guess, as the old app did; once the key is saved it ranks with the model | The guess with no key, never asked again once the key comes | Small | open |
| 12 | 2026-12-02 | edit-question | Every question gets its find and figures steps when added, a written-out one too (they end at once, no call), so editing it into a reference later needs no step started outside the write that made it. The page should not show steps for a written-out problem | Starting the steps only on the edit, which makes that edit impossible to undo | Small | open |
| 13 | 2026-12-02 | edit-question | Editing a problem's text, lookup or pin finds it again at once (a new find on the old one's row); editing a reference into several ("2.1: 1, 4") is refused: add the others as their own problems | Splitting the edit into several problems | Small | open |
| 14 | 2026-12-25 | box-by-hand | Editing a boxed problem's text, lookup or pin drops the student's boxes and looks the problem up; Undo brings the boxes back | Keeping the boxes through an edit, which could silently keep reading the old problem | One line | open |
| 15 | 2026-12-25 | finds | A problem whose lookup fails loses the find it had (an edit to a wrong reference shows "not found", not the old problem). And while a textbook's reading-in waits on the key, credit or the provider, a find waits with it instead of failing "not found", which would have stayed so after the key was saved | Keeping the old find beside the failure; failing at once and Try again by hand | Small | open |
| 16 | 2026-12-25 | box-by-hand | A later "2.9" does not wait for an earlier problem added by boxing whose label is still being read (its label is not known yet): it is looked up in the textbooks as usual, and Try again finds the earlier one | Waiting on every unread boxed problem in the course | Small | open |
| 17 | 2026-12-25 | box-by-hand, purge | Known gap: when a boxed material was removed over a week ago and an edit then drops the boxes, the purge may delete the version; undoing that edit restores boxes on pages that are gone, and the lookup fails saying so | Having the purge read a week of old values in the change log | Medium | open |
| 18 | 2026-12-25 | runner | While work waits on OpenRouter (an outage, or no credit), PSet tries one waiting step every five minutes, so everything carries on by itself; a failed try costs nothing. Before, only Try again or another call that worked restarted it |
| 19 | 2026-12-25 | finds | Known gaps, left for later: while an edited problem's new lookup waits its turn, the find of its old text still shows and prints; and when one textbook's numbering places "3.12" but lacks it while a second textbook is still being read in, the lookup fails and needs Try again |
| 40 | 2026-12-25 | memory | A memory Ask saves is followed from the moment it is saved; New only marks it for a look, and Keep or an edit takes the mark off | Following it only once kept (the student said "remember this", so the next answer ignoring it would look broken) | One `WHERE` | open |
| 41 | 2026-12-25 | memory | Ask's saves run as an undoable action, so the row's Undo is exact even when it corrected an older memory; Ctrl+Z right after Ask saved one also takes it back, and says so | Writing as PSet: Ctrl+Z never meets it, but Undo of a correction could not bring the old words back | Small | open |
| 42 | 2026-12-25 | ask | In a course with several materials, an answer has one textbook it reads as the old tutor did and cites as [p. N]: the one the problem was found in, else the last question's, else the main one. Other materials are searched and read as text, and named in words, not cited; their pages' pictures aren't looked at | Citing any material, which needs the material in the document format's citations, the parser and the page chips | Medium: the document format | open |
| 43 | 2026-12-25 | ask | A question sent while the course is still answering is refused (the button is Stop then, K11); one waiting on credit is not in the way of the next | Queueing it | Small | open |
| 44 | 2026-12-25 | ask | Ask has its own limit on the runner, so an answer never waits behind guides being written; courses answer side by side, one answer a course | Sharing the Writer's limit | One constant | open |
| 45 | 2026-12-25 | ask | Ask runs no catalog actions yet, only its own memory saves (C4 allows undoable, free ones) | Offering it all of them now: more tools in every prompt, untested against the old answers | Medium | open |
| 46 | 2026-12-25 | ask | A stopped answer can be answered again on the server (`ask.retry`), as a failed one can; the pane's design offers it on failed ones only (A4) | Refusing it | One line | open |
| 47 | 2026-12-25 | ask | Sending a question is not undoable, and there is no action to remove a single one: Clear is the way, for the whole conversation, with Undo (A3: history is append-only) | Remove one question | Small | open |
| 48 | 2026-12-25 | ask | Pictures are kept in the database as JPEGs of at most 2000 px a side, turned upright, up to 6 a question; one never sent goes after a day. Earlier questions' pictures aren't sent to the model again, only mentioned | Files in the data folder; sending every earlier picture with every question (cost) | Small | open |
| 49 | 2026-12-25 | ask | A course with no materials can still be asked in: the prompt says there is nothing to read or cite | Refusing until something is added | Small | open |
| 50 | 2026-12-25 | ask | The "Not from your course" tag (K19) is not built: the model would have to say which blocks are its own, which changes the old prompt and the document format | Asking for it now, without an eval of what it does to answers | Medium: prompt, format, an eval | open |
| 51 | 2026-12-25 | memory, undo | Undoing the removal of a memory whose words were added again since leaves two that say the same; forget one | Refusing that Undo, which would need a check of its own inside the general Undo | Small | open |
