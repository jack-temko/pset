# First version: UI decisions to review

## Status

Open. Jack asked on 2026-12-25 for the rewrite to go on without him and for the big
decisions at the end. These are the ones the screens needed, made by the session
building track 8 of [backend-courses.md](backend-courses.md). The smaller ones are in
each unit's spec, dated 2026-12-25.

## Information

| #   | Decision                                                                                                                             | Why                                                                                                                                                               | To change it                                                    |
| --- | ------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| U1  | **Every removal is said in the one toast, with Undo**, and the row goes at once. It replaces the "Deleted … · Undo" row in the list. | Jack: "toasts are fine for this". Deleting a course leaves its page, so a row could not hold its Undo; one place also matches Ctrl+Z, which already speaks there. | Small: the toast's `onUndo`, and an Undo row back in each list. |
| U2  | **Add course is a button on Home's Courses heading**; the name is typed in a new row, and Enter opens the course.                    | The screens grill lists it and no unit had it. Adding lands where the next step is (its materials).                                                               | Small: one part of `assignment-row/home.tsx`.                   |
| U3  | **Study by day shows as empty until the backend can read it** (gap 13), not as sample numbers.                                       | A made-up heatmap on a real screen can't be told from a real one.                                                                                                 | None: it fills in when the read lands.                          |
| U4  | **A done or turned-in assignment leaves Home's list at once.**                                                                       | The list is what to do next; otherwise a finished one stays "overdue".                                                                                            | Small: `homeSets` in `web/src/data/home.ts`.                    |
