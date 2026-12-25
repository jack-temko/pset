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
| U5 | **Add assignment offers two ways**: from a sheet, or an empty one to type problems into. | Not every course gives a PDF; the page had only the file picker. | Small: `AddAssignment` in `units/course/page.tsx`. |
| U6 | **A sheet that was read is reviewed on the course page**: its lines with ticks over the list, one Add. What is no problem starts unticked. | You decide what goes in, and a reading can be wrong. No unit had this. It adds and updates; it does not yet offer to rewrite changed notes or take out problems a new sheet dropped. | Medium: `units/course/read.tsx`; the backend already gives both. |
| U7 | **Removing a course asks nothing.** The typed-name dialog is gone; the toast counts what went and has Undo, for a week. | "Undo, no confirms", courses included. | Small: the danger dialog still exists. |
| U8 | **Textbooks sit apart, over Materials**, when there are any. | PSet looks problems up in them first, so which side a book is on matters. | Small. |
| U4  | **A done or turned-in assignment leaves Home's list at once.**                                                                       | The list is what to do next; otherwise a finished one stays "overdue".                                                                                            | Small: `homeSets` in `web/src/data/home.ts`.                    |
