// Generated from the error catalog (internal/errs) by tools/errcatalog. Do not edit.
import type { Action, Scope } from './errs';

export type ErrorId =
  | "action.blocked"
  | "action.unknown"
  | "action.wrote_twice"
  | "activity.bad_id"
  | "activity.bad_question_id"
  | "activity.bad_since"
  | "activity.bad_times"
  | "activity.not_homework"
  | "activity.unknown_kind"
  | "agent.no_answer"
  | "ask.empty_question"
  | "ask.question_too_long"
  | "ask.selection_too_long"
  | "ask.turn_failed"
  | "book.duplicate"
  | "book.not_found"
  | "condition.data_folder"
  | "condition.database"
  | "condition.disk_space"
  | "condition.pdf_reader"
  | "condition.scan_reader"
  | "course.name_empty"
  | "course.name_too_long"
  | "day.bad_since"
  | "day.bad_zone"
  | "embed.failed"
  | "embed.model_missing"
  | "embed.unreachable"
  | "errors.clear_failed"
  | "errors.read_failed"
  | "events.no_streaming"
  | "health.make_folder_failed"
  | "health.pull_failed"
  | "homework.bad_due_date"
  | "homework.bad_image"
  | "homework.bad_position"
  | "homework.bad_stage"
  | "homework.bad_url"
  | "homework.box_kind_mixed"
  | "homework.box_no_text"
  | "homework.box_off_book"
  | "homework.box_off_page"
  | "homework.boxes_unreadable"
  | "homework.draft_too_long"
  | "homework.empty_worksheet"
  | "homework.figure_busy"
  | "homework.file_kind"
  | "homework.file_too_big"
  | "homework.image_too_big"
  | "homework.no_boxes"
  | "homework.no_drafts"
  | "homework.no_figure"
  | "homework.no_groups"
  | "homework.no_homework_found"
  | "homework.no_page_for_question"
  | "homework.no_source"
  | "homework.not_found_in_book"
  | "homework.note_too_long"
  | "homework.nothing_to_add"
  | "homework.page_empty"
  | "homework.page_outside"
  | "homework.page_refused"
  | "homework.page_unreachable"
  | "homework.page_unreadable"
  | "homework.pdf_unreadable"
  | "homework.question_failed"
  | "homework.read_failed"
  | "homework.reading_empty"
  | "homework.reading_line_too_long"
  | "homework.reading_too_long"
  | "homework.reply_unreadable"
  | "homework.text_too_long"
  | "homework.title_empty"
  | "homework.title_too_long"
  | "homework.too_many_boxes"
  | "homework.too_many_drafts"
  | "homework.too_many_images"
  | "homework.too_many_lines"
  | "homework.too_many_notes"
  | "import.cancelled"
  | "import.failed"
  | "import.pages_unread"
  | "import.pdf_empty"
  | "import.pdf_unreadable"
  | "import.stopped"
  | "internal.data"
  | "internal.database"
  | "internal.disk"
  | "internal.unexpected"
  | "key.missing"
  | "key.out_of_credit"
  | "key.refused"
  | "library.bad_cover"
  | "library.bad_problem_form"
  | "library.bad_problem_where"
  | "library.no_ollama"
  | "library.not_pdf"
  | "library.run_bad_offset"
  | "library.run_outside"
  | "library.runs_empty"
  | "library.title_empty"
  | "material.duplicate"
  | "material.no_address"
  | "material.not_pdf"
  | "material.pages_unread"
  | "material.pdf_empty"
  | "material.pdf_unreadable"
  | "material.title_empty"
  | "material.title_too_long"
  | "material.upload_gone"
  | "memory.empty"
  | "memory.too_long"
  | "model.busy"
  | "model.cut"
  | "model.rejected"
  | "model.unknown"
  | "model.unreachable"
  | "place.bad"
  | "remember.duplicate"
  | "remember.empty"
  | "remember.too_long"
  | "request.foreign_origin"
  | "request.gone"
  | "request.invalid_json"
  | "request.no_file"
  | "request.not_found"
  | "request.not_local"
  | "request.not_multipart"
  | "request.stale"
  | "request.too_large"
  | "request.unreachable"
  | "request.upload_cut"
  | "runner.incident_gone"
  | "settings.key_empty"
  | "settings.name_too_long"
  | "settings.reset_meanwhile"
  | "settings.test_failed"
  | "spend.bad_since"
  | "store.already_undone"
  | "store.changed_since"
  | "store.no_streaming"
  | "store.not_undoable"
  | "store.nothing_to_undo"
  | "store.rewritten_since"
  | "study.bad_id"
  | "study.bad_question_id"
  | "study.bad_since"
  | "study.bad_times"
  | "study.not_homework"
  | "study.unknown_kind"
  | "update.already_installing"
  | "update.check_unreachable"
  | "update.download_failed"
  | "update.github_error"
  | "update.no_program_file"
  | "update.no_release"
  | "update.no_release_key"
  | "update.not_for_this_computer"
  | "update.not_trusted"
  | "update.not_writable"
  | "update.nothing_to_install"
  | "update.replace_failed"
  | "update.source_build"
  | "update.unreadable_release"
  | "update.unsupported_system"
  | "webpage.bad_address"
  | "webpage.cut_off"
  | "webpage.empty"
  | "webpage.not_a_page"
  | "webpage.not_public"
  | "webpage.refused"
  | "webpage.sign_in"
  | "webpage.too_big"
  | "webpage.too_many_redirects"
  | "webpage.unreachable"
  | "work.bad_due_date"
  | "work.bad_pin_page"
  | "work.bad_reveal"
  | "work.draft_too_long"
  | "work.edit_many_problems"
  | "work.no_drafts"
  | "work.no_groups"
  | "work.no_homework_found"
  | "work.not_found"
  | "work.note_too_long"
  | "work.nothing_to_add"
  | "work.pdf_unreadable"
  | "work.reply_unreadable"
  | "work.title_empty"
  | "work.title_too_long"
  | "work.too_many_drafts"
  | "work.too_many_notes"
;

export interface CatalogEntry {
  what: string;
  why?: string;
  fix?: string;
  action?: Action;
  scope: Scope;
  status: number;
  owner: string;
}

export const ERRORS: Record<ErrorId, CatalogEntry> = {
  "action.blocked": {
    what: "{name} can't run yet.",
    why: "{why}.",
    fix: "{fix}.",
    action: "open_settings",
    scope: "inline",
    status: 409,
    owner: "action",
  },
  "action.unknown": {
    what: "PSet doesn't know how to do that.",
    why: "The page asked for an action this version of PSet doesn't have.",
    fix: "Reload the page.",
    action: "reload",
    scope: "inline",
    status: 404,
    owner: "action",
  },
  "action.wrote_twice": {
    what: "Something went wrong inside PSet.",
    why: "An action tried to save its changes in two parts.",
    scope: "inline",
    status: 500,
    owner: "action",
  },
  "activity.bad_id": {
    what: "Name the stretch with an id of up to 64 characters.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "activity.bad_question_id": {
    what: "A question's id is up to 64 characters.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "activity.bad_since": {
    what: "Say when the week starts, as an RFC 3339 time.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "activity.bad_times": {
    what: "Say when the stretch started and ended, as RFC 3339 times.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "activity.not_homework": {
    what: "Only homework time is for a question.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "activity.unknown_kind": {
    what: "There's no activity called {kind}.",
    scope: "field",
    status: 422,
    owner: "activity",
  },
  "agent.no_answer": {
    what: "The model stopped without writing an answer.",
    why: "It ended its turn with nothing written, or left a part out, even when asked again.",
    fix: "Trying again usually works.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "agent",
  },
  "ask.empty_question": {
    what: "Ask something.",
    scope: "field",
    status: 422,
    owner: "ask",
  },
  "ask.question_too_long": {
    what: "That's too long for one question.",
    scope: "field",
    status: 422,
    owner: "ask",
  },
  "ask.selection_too_long": {
    what: "That selection is too long to ask about. Pick a smaller piece.",
    scope: "field",
    status: 422,
    owner: "ask",
  },
  "ask.turn_failed": {
    what: "Couldn't answer that.",
    why: "Something went wrong while the tutor was answering.",
    fix: "Ask again.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "ask",
  },
  "book.duplicate": {
    what: "{title} is already on your shelf.",
    why: "This is the same file as a book you already added.",
    fix: "Open the one on your shelf.",
    action: "open_book",
    scope: "inline",
    status: 409,
    owner: "library",
  },
  "book.not_found": {
    what: "That book isn't on your shelf.",
    why: "It was removed, or the link is out of date.",
    fix: "Go back to your shelf and open it from there.",
    scope: "inline",
    status: 404,
    owner: "errs",
  },
  "condition.data_folder": {
    what: "PSet can't use its data folder.",
    why: "The folder is missing, or PSet isn't allowed to write to it.",
    fix: "Check the data folder in Settings, then try again.",
    action: "open_settings",
    scope: "inline",
    status: 503,
    owner: "condition",
  },
  "condition.database": {
    what: "PSet can't open or write its database.",
    why: "The file may be read-only, damaged, or on a drive that went away.",
    fix: "Check the database in Settings, then try again.",
    action: "open_settings",
    scope: "inline",
    status: 503,
    owner: "condition",
  },
  "condition.disk_space": {
    what: "The disk is full.",
    why: "PSet needs room for pages, images and its database.",
    fix: "Free some space, then try again.",
    action: "retry",
    scope: "inline",
    status: 507,
    owner: "condition",
  },
  "condition.pdf_reader": {
    what: "PSet can't read PDFs on this computer.",
    why: "Poppler, the program PSet reads PDFs with, isn't installed.",
    fix: "Install Poppler (Settings shows how), then try again.",
    action: "open_settings",
    scope: "inline",
    status: 503,
    owner: "condition",
  },
  "condition.scan_reader": {
    what: "PSet can't read scanned pages on this computer.",
    why: "Tesseract, the program PSet reads scans with, isn't installed.",
    fix: "Install Tesseract (Settings shows how), then try again.",
    action: "open_settings",
    scope: "inline",
    status: 503,
    owner: "condition",
  },
  "course.name_empty": {
    what: "Give the course a name.",
    scope: "field",
    status: 422,
    owner: "course",
  },
  "course.name_too_long": {
    what: "Keep it under {max} characters.",
    scope: "field",
    status: 422,
    owner: "course",
  },
  "day.bad_since": {
    what: "Say which day to start from, as YYYY-MM-DD.",
    scope: "field",
    status: 422,
    owner: "day",
  },
  "day.bad_zone": {
    what: "There's no time zone called {zone}.",
    scope: "field",
    status: 422,
    owner: "day",
  },
  "embed.failed": {
    what: "Ollama couldn't build the book's search.",
    why: "Ollama answered with an error. It may be out of memory or missing its model.",
    fix: "Settings, under Health, says how to check it, then try again.",
    action: "open_settings",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "embed.model_missing": {
    what: "Ollama doesn't have {model} yet.",
    why: "PSet searches your materials with it, and Ollama hasn't downloaded it.",
    fix: "Download it from Settings, under Health (about 270 MB).",
    action: "open_settings",
    scope: "inline",
    status: 503,
    owner: "health",
  },
  "embed.unreachable": {
    what: "PSet couldn't reach Ollama.",
    why: "Ollama searches your books, and it isn't running or isn't answering.",
    fix: "Settings, under Health, says how to start it.",
    action: "open_settings",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "errors.clear_failed": {
    what: "Couldn't clear the list of errors.",
    why: "PSet's database didn't answer.",
    fix: "Try again. If it keeps happening, check the database in Settings.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errlog",
  },
  "errors.read_failed": {
    what: "Couldn't read the list of errors.",
    why: "PSet's database didn't answer.",
    fix: "Try again. If it keeps happening, check the database in Settings.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errlog",
  },
  "events.no_streaming": {
    what: "PSet can't keep this page up to date.",
    why: "The connection between the page and PSet can't carry live updates.",
    fix: "Reload the page. If it keeps happening, report it with the details.",
    action: "reload",
    scope: "inline",
    status: 500,
    owner: "events",
  },
  "health.make_folder_failed": {
    what: "Couldn't create the data folder.",
    why: "PSet isn't allowed to create it there, or the disk is full.",
    fix: "Create the folder yourself, or free up space, then check again.",
    scope: "inline",
    status: 422,
    owner: "health",
  },
  "health.pull_failed": {
    what: "Ollama couldn't download {model}.",
    why: "Ollama isn't running, or the download was cut off.",
    fix: "Start Ollama and check the internet connection, then try again.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "health",
  },
  "homework.bad_due_date": {
    what: "That isn't a date.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.bad_image": {
    what: "That isn't a PNG or JPEG image.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.bad_position": {
    what: "Position {to} is outside the set (1 to {n}).",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.bad_stage": {
    what: "There's no stage called {stage}.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.bad_url": {
    what: "That isn't a web page's address.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.box_kind_mixed": {
    what: "A box is either the problem's words or a figure.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.box_no_text": {
    what: "Box the problem's words too, not only its figure.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.box_off_book": {
    what: "A box is on a page the book doesn't have.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.box_off_page": {
    what: "A box runs off its page.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.boxes_unreadable": {
    what: "Couldn't read the words in the boxes.",
    why: "The boxed text was too small or unclear to read.",
    fix: "Box the problem's text again, a little larger.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.draft_too_long": {
    what: "One of these is too long for a single question.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.empty_worksheet": {
    what: "There is nothing to print yet.",
    why: "A worksheet needs at least one question.",
    fix: "Add a question before printing the worksheet.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.figure_busy": {
    what: "Its figure is still being read.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.file_kind": {
    what: "Send a PDF, a photo, or a text file.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.file_too_big": {
    what: "That file is too big for an assignment.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.image_too_big": {
    what: "Keep the image under {max} MB.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_boxes": {
    what: "Draw a box around the problem first.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_drafts": {
    what: "Write at least one question.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_figure": {
    what: "This question has no figure to read.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_groups": {
    what: "Pick at least one due date to add.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_homework_found": {
    what: "Didn't find any homework in it.",
    why: "The model read it and found no problems to do.",
    fix: "If the homework is there, paste just that part.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.no_page_for_question": {
    what: "This question isn't in the book, so it has no page.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.no_source": {
    what: "Give a file, a web page's address, or the assignment's text.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.not_found_in_book": {
    what: "Couldn't find {name} in this book.",
    why: "PSet looked through {where} and didn't see it.",
    fix: "Show where it is on the page, or give its printed page. If it isn't from this book, paste it.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.note_too_long": {
    what: "Keep each note under {max} characters.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.nothing_to_add": {
    what: "There's nothing left to add or change in those.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.page_empty": {
    what: "That page has no text to read.",
    why: "It may be an image, or built with scripts PSet doesn't run.",
    fix: "Paste its text or photograph it instead.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.page_outside": {
    what: "The book doesn't have that page.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.page_refused": {
    what: "That page wouldn't open.",
    why: "It answered {status}, which usually means it is behind a login.",
    fix: "Paste its text or photograph it instead.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.page_unreachable": {
    what: "Couldn't reach that page.",
    why: "The address didn't answer, or the internet connection is down.",
    fix: "Check the address and the connection, then try again.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.page_unreadable": {
    what: "Couldn't read that page.",
    why: "The page's answer broke off.",
    fix: "Try again.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.pdf_unreadable": {
    what: "That PDF couldn't be read.",
    why: "PSet couldn't get any text or pages out of it.",
    fix: "Photograph the page, or paste the text instead.",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.question_failed": {
    what: "Couldn't {step} {name}.",
    why: "Something went wrong while it was being worked on.",
    fix: "Trying again usually works.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.read_failed": {
    what: "Couldn't read the assignment.",
    why: "Something went wrong while PSet was reading it.",
    fix: "Try again, or paste just the part with the problems.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.reading_empty": {
    what: "Write at least one line.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.reading_line_too_long": {
    what: "Keep each line under {max} characters.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.reading_too_long": {
    what: "Keep it to {max} lines.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.reply_unreadable": {
    what: "Couldn't make out the assignment's homework.",
    why: "The model's answer wasn't in a form PSet could read.",
    fix: "Try again, or paste just the part with the problems.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "homework",
  },
  "homework.text_too_long": {
    what: "That's too long for a single question.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.title_empty": {
    what: "Give it a title.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.title_too_long": {
    what: "Keep the title under {max} characters.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.too_many_boxes": {
    what: "That's more than {max} boxes for one problem.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.too_many_drafts": {
    what: "That's more than {max} questions at once. Add them in smaller batches.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.too_many_images": {
    what: "A question holds at most {max} images.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.too_many_lines": {
    what: "That's more than {max} lines at once.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "homework.too_many_notes": {
    what: "Keep it to {max} notes.",
    scope: "field",
    status: 422,
    owner: "homework",
  },
  "import.cancelled": {
    what: "{title} was cancelled before it started.",
    why: "You stopped it before PSet began.",
    fix: "Try again to start it.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "import.failed": {
    what: "Couldn't prepare {title}.",
    why: "Something went wrong while PSet was preparing it.",
    fix: "Try again.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "import.pages_unread": {
    what: "Some pages couldn't be read.",
    why: "PSet's text reader, Tesseract, failed on {count} ({list}).",
    fix: "Try again, or check that Tesseract works in Settings.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "import.pdf_empty": {
    what: "This PDF has no pages.",
    why: "The file opened but holds nothing to read.",
    fix: "Try a different copy of the file.",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "import.pdf_unreadable": {
    what: "This PDF can't be read.",
    why: "PSet couldn't open it, so it may be damaged or locked.",
    fix: "Try a different copy of the file.",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "import.stopped": {
    what: "{title} was stopped.",
    why: "You stopped it before it finished.",
    fix: "Try again to carry on where it left off.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "internal.data": {
    what: "PSet couldn't make sense of some of its own data.",
    why: "A stored or sent value wasn't in the form PSet expects.",
    fix: "Try again. If it keeps happening, copy the details and report it.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errs",
  },
  "internal.database": {
    what: "PSet's database didn't answer.",
    why: "Reading or writing its data failed.",
    fix: "Try again. If it keeps happening, check the database in Settings.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errs",
  },
  "internal.disk": {
    what: "PSet couldn't read or write a file.",
    why: "The disk may be full, or PSet isn't allowed to use that folder.",
    fix: "Free some space or check the folder's permissions, then try again.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errs",
  },
  "internal.unexpected": {
    what: "Something went wrong inside PSet.",
    why: "PSet hit a problem it has no name for.",
    fix: "Try again. If it keeps happening, copy the details and report it.",
    action: "retry",
    scope: "inline",
    status: 500,
    owner: "errs",
  },
  "key.missing": {
    what: "There's no OpenRouter key yet.",
    why: "PSet needs a key to read pages and write answers.",
    fix: "Add your OpenRouter key in Settings, under Model.",
    action: "open_settings",
    scope: "inline",
    status: 422,
    owner: "llm",
  },
  "key.out_of_credit": {
    what: "PSet can't use OpenRouter.",
    why: "Your OpenRouter account is out of credit.",
    fix: "Add credit on OpenRouter, then try again.",
    scope: "inline",
    status: 422,
    owner: "llm",
  },
  "key.refused": {
    what: "OpenRouter refused the key.",
    why: "The key in Settings may be wrong, expired or deleted.",
    fix: "Check the key in Settings, then try again.",
    action: "open_settings",
    scope: "inline",
    status: 422,
    owner: "llm",
  },
  "library.bad_cover": {
    what: "That isn't one of the cover colours.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.bad_problem_form": {
    what: "That isn't a way of numbering problems.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.bad_problem_where": {
    what: "Problems sit after each section or at each chapter's end.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.no_ollama": {
    what: "PSet can't reach Ollama.",
    why: "Ollama searches your books, and it isn't answering.",
    fix: "Settings, under Health, says how to start it.",
    action: "open_settings",
    scope: "inline",
    status: 422,
    owner: "library",
  },
  "library.not_pdf": {
    what: "That isn't a PDF.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.run_bad_offset": {
    what: "PDF page {from} can't be printed as page {printed}.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.run_outside": {
    what: "Each PDF page has to be inside the book: 1 to {max}.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.runs_empty": {
    what: "Say where printed page 1 is.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "library.title_empty": {
    what: "A book needs a title.",
    scope: "field",
    status: 422,
    owner: "library",
  },
  "material.duplicate": {
    what: "{title} is already in this course.",
    why: "This is the same file as a material the course already has.",
    fix: "Open the one the course has.",
    scope: "inline",
    status: 409,
    owner: "material",
  },
  "material.no_address": {
    what: "{title} has no web address to check.",
    why: "It was uploaded, not added from the web.",
    fix: "Upload a new version instead.",
    scope: "inline",
    status: 409,
    owner: "material",
  },
  "material.not_pdf": {
    what: "That isn't a PDF.",
    scope: "field",
    status: 422,
    owner: "material",
  },
  "material.pages_unread": {
    what: "Some pages couldn't be read.",
    why: "PSet's text reader, Tesseract, failed on {count} ({list}).",
    fix: "Try again, or check that Tesseract works in Settings.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "material",
  },
  "material.pdf_empty": {
    what: "This PDF has no pages.",
    why: "The file opened but holds nothing to read.",
    fix: "Try a different copy of the file.",
    scope: "inline",
    status: 422,
    owner: "material",
  },
  "material.pdf_unreadable": {
    what: "This PDF can't be read.",
    why: "PSet couldn't open it, so it may be damaged or locked.",
    fix: "Try a different copy of the file.",
    scope: "inline",
    status: 422,
    owner: "material",
  },
  "material.title_empty": {
    what: "Give it a title.",
    scope: "field",
    status: 422,
    owner: "material",
  },
  "material.title_too_long": {
    what: "Keep it under {max} characters.",
    scope: "field",
    status: 422,
    owner: "material",
  },
  "material.upload_gone": {
    what: "That upload isn't there any more.",
    why: "An upload is kept a day, or it was added already.",
    fix: "Choose the file again.",
    scope: "inline",
    status: 404,
    owner: "material",
  },
  "memory.empty": {
    what: "Write what to remember.",
    scope: "field",
    status: 422,
    owner: "memory",
  },
  "memory.too_long": {
    what: "Keep it to a sentence or two ({max} characters at most).",
    scope: "field",
    status: 422,
    owner: "memory",
  },
  "model.busy": {
    what: "OpenRouter didn't answer properly.",
    why: "OpenRouter is busy or having trouble right now.",
    fix: "Try again in a minute.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "model.cut": {
    what: "The model's answer stopped partway.",
    why: "The connection to the model dropped while it was writing.",
    fix: "Trying again usually works.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "model.rejected": {
    what: "OpenRouter turned the request down.",
    why: "OpenRouter refused it for a reason PSet has no name for.",
    fix: "Try again. If it keeps happening, copy the details and report it.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "model.unknown": {
    what: "OpenRouter doesn't know a model PSet uses.",
    why: "A model PSet relies on was renamed or removed.",
    fix: "Check for a PSet update.",
    action: "check_update",
    scope: "inline",
    status: 422,
    owner: "llm",
  },
  "model.unreachable": {
    what: "PSet couldn't reach OpenRouter.",
    why: "The internet connection is down, or OpenRouter didn't answer in time.",
    fix: "Check the internet connection, then try again.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "llm",
  },
  "place.bad": {
    what: "PSet couldn't remember where you were.",
    why: "The page sent a place it can't keep: {why}.",
    fix: "Reload the page.",
    action: "reload",
    scope: "inline",
    status: 400,
    owner: "place",
  },
  "remember.duplicate": {
    what: "PSet already remembers that.",
    scope: "field",
    status: 422,
    owner: "remember",
  },
  "remember.empty": {
    what: "Write what to remember.",
    scope: "field",
    status: 422,
    owner: "remember",
  },
  "remember.too_long": {
    what: "Keep it to a sentence or two ({max} characters at most).",
    scope: "field",
    status: 422,
    owner: "remember",
  },
  "request.foreign_origin": {
    what: "PSet refused that change.",
    why: "PSet takes changes only from its own page.",
    fix: "Make the change from PSet's own page.",
    scope: "inline",
    status: 403,
    owner: "errs",
  },
  "request.gone": {
    what: "That {thing} isn't there.",
    why: "It was removed, or the page is out of date.",
    fix: "Reload the page to see what is there now.",
    action: "reload",
    scope: "inline",
    status: 404,
    owner: "errs",
  },
  "request.invalid_json": {
    what: "PSet couldn't read what was sent.",
    why: "The page and PSet's server are out of step, which happens after an update.",
    fix: "Reload the page and try again.",
    action: "reload",
    scope: "inline",
    status: 400,
    owner: "errs",
  },
  "request.no_file": {
    what: "No file came with the upload.",
    scope: "field",
    status: 422,
    owner: "httpx",
  },
  "request.not_found": {
    what: "PSet's server doesn't have what the page asked for.",
    why: "The page and the server are out of step, which happens after an update.",
    fix: "Reload the page.",
    action: "reload",
    scope: "inline",
    status: 404,
    owner: "errs",
  },
  "request.not_local": {
    what: "PSet refused that request.",
    why: "PSet answers only requests addressed to this computer, as localhost.",
    fix: "Open PSet at http://localhost and try again.",
    scope: "inline",
    status: 403,
    owner: "errs",
  },
  "request.not_multipart": {
    what: "Send the file as a multipart upload.",
    scope: "field",
    status: 422,
    owner: "httpx",
  },
  "request.stale": {
    what: "That {thing} has moved on.",
    why: "It isn't in the state this needs, so the page is out of date.",
    fix: "Reload the page to see where it stands.",
    action: "reload",
    scope: "inline",
    status: 422,
    owner: "errs",
  },
  "request.too_large": {
    what: "That's too much to send in one request.",
    why: "A single request is limited to {limit} MB.",
    fix: "Send it in smaller pieces.",
    scope: "inline",
    status: 413,
    owner: "errs",
  },
  "request.unreachable": {
    what: "PSet can't reach its server.",
    why: "The server may have stopped, or the computer went to sleep.",
    fix: "Start PSet again, then try again.",
    action: "retry",
    scope: "screen",
    status: 422,
    owner: "errs",
  },
  "request.upload_cut": {
    what: "The upload was cut off.",
    scope: "field",
    status: 422,
    owner: "httpx",
  },
  "runner.incident_gone": {
    what: "That error is no longer there.",
    why: "It was resolved, or what it was about was removed.",
    scope: "inline",
    status: 404,
    owner: "runner",
  },
  "settings.key_empty": {
    what: "Paste your OpenRouter key first.",
    scope: "field",
    status: 422,
    owner: "settings",
  },
  "settings.name_too_long": {
    what: "Keep it under {max} characters.",
    scope: "field",
    status: 422,
    owner: "settings",
  },
  "settings.reset_meanwhile": {
    what: "PSet was reset while the key was being tested. Save it again.",
    scope: "field",
    status: 422,
    owner: "settings",
  },
  "settings.test_failed": {
    what: "Couldn't connect with that key.",
    why: "PSet couldn't finish the test.",
    fix: "Try again in a minute.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "settings",
  },
  "spend.bad_since": {
    what: "Say when to count from, as an RFC 3339 time.",
    scope: "field",
    status: 422,
    owner: "spend",
  },
  "store.already_undone": {
    what: "That was already undone.",
    why: "It was taken back earlier, perhaps from another tab.",
    scope: "inline",
    status: 409,
    owner: "store",
  },
  "store.changed_since": {
    what: "That can't be undone on its own.",
    why: "You changed the same thing again afterwards.",
    fix: "Undo the newer change first.",
    scope: "inline",
    status: 409,
    owner: "store",
  },
  "store.no_streaming": {
    what: "PSet couldn't keep this page up to date.",
    why: "The connection can't stream updates.",
    fix: "Reload the page.",
    scope: "inline",
    status: 500,
    owner: "store",
  },
  "store.not_undoable": {
    what: "That can't be undone.",
    why: "It made something PSet has no way to take back.",
    scope: "inline",
    status: 409,
    owner: "store",
  },
  "store.nothing_to_undo": {
    what: "There's nothing to undo.",
    why: "Nothing you did in the last week is left to take back.",
    scope: "inline",
    status: 404,
    owner: "store",
  },
  "store.rewritten_since": {
    what: "That can't be undone any more.",
    why: "PSet has worked on it since, and undoing would throw that away.",
    scope: "inline",
    status: 409,
    owner: "store",
  },
  "study.bad_id": {
    what: "Name the stretch with an id of up to 64 characters.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "study.bad_question_id": {
    what: "A question's id is up to 64 characters.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "study.bad_since": {
    what: "Say when the week starts, as an RFC 3339 time.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "study.bad_times": {
    what: "Say when the stretch started and ended, as RFC 3339 times.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "study.not_homework": {
    what: "Only homework time is for a question.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "study.unknown_kind": {
    what: "There's no activity called {kind}.",
    scope: "field",
    status: 422,
    owner: "study",
  },
  "update.already_installing": {
    what: "An update is already being installed.",
    why: "Another request started it a moment ago.",
    fix: "Wait for PSet to restart.",
    scope: "inline",
    status: 409,
    owner: "update",
  },
  "update.check_unreachable": {
    what: "Couldn't look for an update.",
    why: "PSet couldn't reach GitHub.",
    fix: "Check the internet connection, then try again.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.download_failed": {
    what: "The update wasn't installed.",
    why: "The download failed or broke off. Nothing was changed.",
    fix: "Check the internet connection, then try again.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.github_error": {
    what: "Couldn't look for an update.",
    why: "GitHub answered with an error (HTTP {status}).",
    fix: "Try again in a minute.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.no_program_file": {
    what: "PSet can't update itself here.",
    why: "PSet can't find its own program file.",
    fix: "Run the installer again.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "update.no_release": {
    what: "There is no published release yet.",
    why: "No version of PSet has been published to update to.",
    scope: "inline",
    status: 404,
    owner: "update",
  },
  "update.no_release_key": {
    what: "PSet can't update itself here.",
    why: "This build has no release key, so it can't tell a real update from a fake one.",
    fix: "Install an official release.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "update.not_for_this_computer": {
    what: "The update wasn't installed.",
    why: "This release has no build that runs on this computer. Nothing was changed.",
    fix: "Check the releases page for a build that does.",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.not_trusted": {
    what: "The update wasn't installed.",
    why: "PSet couldn't verify the download, so it threw it away. Nothing was changed.",
    fix: "Try again later. If it keeps happening, copy the details and report it.",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.not_writable": {
    what: "PSet can't update itself here.",
    why: "PSet can't write to {dir}, where it is installed, so it can't replace itself.",
    fix: "Run the installer again instead.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "update.nothing_to_install": {
    what: "There is no newer version to install.",
    why: "PSet hasn't found one yet.",
    fix: "Check for updates first.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "update.replace_failed": {
    what: "The update wasn't installed.",
    why: "PSet couldn't put the new program in place. Nothing was changed.",
    fix: "Make sure PSet's folder can be written to, or run the installer again.",
    scope: "inline",
    status: 500,
    owner: "update",
  },
  "update.source_build": {
    what: "PSet can't update itself here.",
    why: "This is a build from source.",
    fix: "Update it by pulling and rebuilding.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "update.unreadable_release": {
    what: "Couldn't look for an update.",
    why: "GitHub's answer wasn't in a shape PSet can read.",
    fix: "Try again later. If it keeps happening, copy the details and report it.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "update",
  },
  "update.unsupported_system": {
    what: "PSet can't update itself here.",
    why: "Updating itself isn't supported on this system.",
    fix: "Run the installer for the new version instead.",
    scope: "inline",
    status: 422,
    owner: "update",
  },
  "webpage.bad_address": {
    what: "That isn't a web page's address.",
    scope: "field",
    status: 422,
    owner: "webpage",
  },
  "webpage.cut_off": {
    what: "Couldn't read that page.",
    why: "The page's answer broke off.",
    fix: "Try again.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "webpage",
  },
  "webpage.empty": {
    what: "That page has no text to read.",
    why: "It may be an image, or built with scripts PSet doesn't run.",
    fix: "Open it in your browser, save it as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.not_a_page": {
    what: "That address isn't a web page or a PDF.",
    why: "PSet reads web pages and PDFs from an address.",
    fix: "Open it in your browser, save it as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.not_public": {
    what: "PSet only opens pages on the public internet.",
    why: "That address is on this computer or a private network.",
    fix: "Save the page as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.refused": {
    what: "That page wouldn't open.",
    why: "The site answered {status}.",
    fix: "Check the address, or save the page as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.sign_in": {
    what: "That page needs you to sign in.",
    why: "PSet opens pages without your account, so it only sees the sign-in page.",
    fix: "Open it in your browser, save it as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.too_big": {
    what: "That page is too big to bring in.",
    why: "PSet takes up to {max} from a web address.",
    fix: "Save it as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.too_many_redirects": {
    what: "That page wouldn't open.",
    why: "It kept sending PSet on to another address, which usually means it is behind a login.",
    fix: "Save the page as a PDF and upload it.",
    scope: "inline",
    status: 422,
    owner: "webpage",
  },
  "webpage.unreachable": {
    what: "Couldn't reach that page.",
    why: "The address didn't answer, or the internet connection is down.",
    fix: "Check the address and the connection, then try again.",
    action: "retry",
    scope: "inline",
    status: 502,
    owner: "webpage",
  },
  "work.bad_due_date": {
    what: "That isn't a date.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.bad_pin_page": {
    what: "Give a page number from 1, or none.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.bad_reveal": {
    what: "There's no help step called {stage}.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.draft_too_long": {
    what: "Keep each question under {max} characters.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.edit_many_problems": {
    what: "Name one problem here. Add the others as problems of their own.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.no_drafts": {
    what: "Write at least one question.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.no_groups": {
    what: "Pick at least one due date to add.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.no_homework_found": {
    what: "Didn't find any homework in it.",
    why: "The model read it and found no problems to do.",
    fix: "If the homework is there, upload just the pages with it.",
    scope: "inline",
    status: 422,
    owner: "work",
  },
  "work.not_found": {
    what: "Couldn't find {name}.",
    why: "PSet looked in the course's textbooks and earlier assignments and didn't see it.",
    fix: "Show where it is on the page, give its printed page, or write it out.",
    scope: "inline",
    status: 422,
    owner: "work",
  },
  "work.note_too_long": {
    what: "Keep each note under {max} characters.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.nothing_to_add": {
    what: "There's nothing left to add or change in those.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.pdf_unreadable": {
    what: "That PDF couldn't be read.",
    why: "PSet couldn't get any text or pages out of it.",
    fix: "Upload a clearer copy of the sheet.",
    scope: "inline",
    status: 422,
    owner: "work",
  },
  "work.reply_unreadable": {
    what: "Couldn't make out the assignment's homework.",
    why: "The model's answer wasn't in a form PSet could read.",
    fix: "Try again.",
    action: "retry",
    scope: "inline",
    status: 422,
    owner: "work",
  },
  "work.title_empty": {
    what: "Give it a title.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.title_too_long": {
    what: "Keep the title under {max} characters.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.too_many_drafts": {
    what: "That's more than {max} questions at once. Add them in smaller batches.",
    scope: "field",
    status: 422,
    owner: "work",
  },
  "work.too_many_notes": {
    what: "Keep it to {max} notes.",
    scope: "field",
    status: 422,
    owner: "work",
  },
};
