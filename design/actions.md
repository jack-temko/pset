<!-- Generated from the action catalog (internal/action) by tools/actioncatalog. Do not edit. -->

# Actions

Everything a student can do, as the catalog declares it. Each runs through `POST /api/actions/{action}`; the undoable ones are taken back by `POST /api/undo`. A key is corrected in the action's declaration, and this table follows.

<<<<<<< HEAD
38 actions.
=======
36 actions.
>>>>>>> 962b5af (Guides: a rewrite that fails or is cut short leaves the guide before it)

| Id | Name | Key | Needs | Undoable | Costs |
|---|---|---|---|---|---|
| `ask.clear` | Clear conversation |  |  | yes |  |
| `ask.retry` | Answer again |  | `key` |  | yes |
| `ask.send` | Ask |  | `key` |  | yes |
| `ask.stop` | Stop answering |  |  |  |  |
| `course.add` | Add course |  |  | yes |  |
| `course.remove` | Remove course |  |  | yes |  |
| `course.rename` | Rename course |  |  | yes |  |
| `health.get_embeddings` | Download the search model |  |  |  |  |
| `health.make_data_folder` | Make the data folder |  |  |  |  |
| `incident.dismiss` | Dismiss |  |  | yes |  |
| `incident.try_again` | Try again |  |  |  | yes |
| `material.add` | Add material |  | `pdf_reader` | yes | yes |
| `material.remove` | Remove material |  |  | yes |  |
| `material.rename` | Rename material |  |  | yes |  |
| `material.textbook` | Move between Textbooks and Materials |  |  | yes |  |
| `material.version` | Upload a new version |  | `pdf_reader` | yes | yes |
| `memory.add` | Add memory |  |  | yes |  |
| `memory.edit` | Edit memory |  |  | yes |  |
| `memory.keep` | Keep memory |  |  | yes |  |
| `memory.remove` | Forget memory |  |  | yes |  |
| `question.add` | Add problems |  |  | yes |  |
| `question.box` | Box a problem |  |  | yes |  |
| `question.done` | Mark done |  |  | yes |  |
| `question.edit` | Edit problem |  |  | yes |  |
| `question.guide` | Write the guide |  |  |  | yes |
| `question.move` | Move problem |  |  | yes |  |
| `question.notes` | Edit notes |  |  | yes |  |
| `question.point_out` | Show where it is |  |  | yes |  |
| `question.remove` | Remove problem |  |  | yes |  |
| `question.reveal` | Show help |  |  | yes |  |
| `read.dismiss` | Dismiss |  |  | yes |  |
| `read.import` | Add the homework |  |  | yes |  |
| `read.start` | Read an assignment |  |  |  |  |
| `reading.correct` | Correct the reading |  |  | yes |  |
| `set.add` | Add assignment |  |  | yes |  |
| `set.due` | Change due date |  |  | yes |  |
| `set.remove` | Remove assignment |  |  | yes |  |
| `set.rename` | Rename assignment |  |  | yes |  |
| `set.turn_in` | Turn in |  |  | yes |  |
| `time.clear` | Forget time spent |  |  |  |  |
