<!-- Generated from the error catalog (internal/errs) by tools/errcatalog. Do not edit. -->

# Errors

Every error PSet can show. An id is stable; the words are read from the catalog when shown. How to add one, and how a chain of errors is composed, is in `design/backend.md`, Errors.

192 entries.

| Id | What | Why | Fix | Action | Scope | Owner |
|---|---|---|---|---|---|---|
| `action.blocked` | {name} can't run yet. | {why}. | {fix}. | `open_settings` | inline | action |
| `action.unknown` | PSet doesn't know how to do that. | The page asked for an action this version of PSet doesn't have. | Reload the page. | `reload` | inline | action |
| `action.wrote_twice` | Something went wrong inside PSet. | An action tried to save its changes in two parts. |  |  | inline | action |
| `activity.bad_id` | Name the stretch with an id of up to 64 characters. |  |  |  | field | activity |
| `activity.bad_question_id` | A question's id is up to 64 characters. |  |  |  | field | activity |
| `activity.bad_since` | Say when the week starts, as an RFC 3339 time. |  |  |  | field | activity |
| `activity.bad_times` | Say when the stretch started and ended, as RFC 3339 times. |  |  |  | field | activity |
| `activity.not_homework` | Only homework time is for a question. |  |  |  | field | activity |
| `activity.unknown_kind` | There's no activity called {kind}. |  |  |  | field | activity |
| `agent.no_answer` | The model stopped without writing an answer. | It ended its turn with nothing written, or left a part out, even when asked again. | Trying again usually works. | `retry` | inline | agent |
| `ask.empty_question` | Ask something. |  |  |  | field | ask |
| `ask.question_too_long` | That's too long for one question. |  |  |  | field | ask |
| `ask.selection_too_long` | That selection is too long to ask about. Pick a smaller piece. |  |  |  | field | ask |
| `ask.turn_failed` | Couldn't answer that. | Something went wrong while the tutor was answering. | Ask again. | `retry` | inline | ask |
| `book.duplicate` | {title} is already on your shelf. | This is the same file as a book you already added. | Open the one on your shelf. | `open_book` | inline | library |
| `book.not_found` | That book isn't on your shelf. | It was removed, or the link is out of date. | Go back to your shelf and open it from there. |  | inline | errs |
| `condition.data_folder` | PSet can't use its data folder. | The folder is missing, or PSet isn't allowed to write to it. | Check the data folder in Settings, then try again. | `open_settings` | inline | condition |
| `condition.database` | PSet can't open or write its database. | The file may be read-only, damaged, or on a drive that went away. | Check the database in Settings, then try again. | `open_settings` | inline | condition |
| `condition.disk_space` | The disk is full. | PSet needs room for pages, images and its database. | Free some space, then try again. | `retry` | inline | condition |
| `condition.pdf_reader` | PSet can't read PDFs on this computer. | Poppler, the program PSet reads PDFs with, isn't installed. | Install Poppler (Settings shows how), then try again. | `open_settings` | inline | condition |
| `condition.scan_reader` | PSet can't read scanned pages on this computer. | Tesseract, the program PSet reads scans with, isn't installed. | Install Tesseract (Settings shows how), then try again. | `open_settings` | inline | condition |
| `course.name_empty` | Give the course a name. |  |  |  | field | course |
| `course.name_too_long` | Keep it under {max} characters. |  |  |  | field | course |
| `day.bad_since` | Say which day to start from, as YYYY-MM-DD. |  |  |  | field | day |
| `day.bad_zone` | There's no time zone called {zone}. |  |  |  | field | day |
| `embed.failed` | Ollama couldn't build the book's search. | Ollama answered with an error. It may be out of memory or missing its model. | Settings, under Health, says how to check it, then try again. | `open_settings` | inline | llm |
| `embed.model_missing` | Ollama doesn't have {model} yet. | PSet searches your materials with it, and Ollama hasn't downloaded it. | Download it from Settings, under Health (about 270 MB). | `open_settings` | inline | health |
| `embed.unreachable` | PSet couldn't reach Ollama. | Ollama searches your books, and it isn't running or isn't answering. | Settings, under Health, says how to start it. | `open_settings` | inline | llm |
| `errors.clear_failed` | Couldn't clear the list of errors. | PSet's database didn't answer. | Try again. If it keeps happening, check the database in Settings. | `retry` | inline | errlog |
| `errors.read_failed` | Couldn't read the list of errors. | PSet's database didn't answer. | Try again. If it keeps happening, check the database in Settings. | `retry` | inline | errlog |
| `events.no_streaming` | PSet can't keep this page up to date. | The connection between the page and PSet can't carry live updates. | Reload the page. If it keeps happening, report it with the details. | `reload` | inline | events |
| `health.make_folder_failed` | Couldn't create the data folder. | PSet isn't allowed to create it there, or the disk is full. | Create the folder yourself, or free up space, then check again. |  | inline | health |
| `health.pull_failed` | Ollama couldn't download {model}. | Ollama isn't running, or the download was cut off. | Start Ollama and check the internet connection, then try again. | `retry` | inline | health |
| `homework.bad_due_date` | That isn't a date. |  |  |  | field | homework |
| `homework.bad_image` | That isn't a PNG or JPEG image. |  |  |  | field | homework |
| `homework.bad_position` | Position {to} is outside the set (1 to {n}). |  |  |  | field | homework |
| `homework.bad_stage` | There's no stage called {stage}. |  |  |  | field | homework |
| `homework.bad_url` | That isn't a web page's address. |  |  |  | field | homework |
| `homework.box_kind_mixed` | A box is either the problem's words or a figure. |  |  |  | field | homework |
| `homework.box_no_text` | Box the problem's words too, not only its figure. |  |  |  | field | homework |
| `homework.box_off_book` | A box is on a page the book doesn't have. |  |  |  | field | homework |
| `homework.box_off_page` | A box runs off its page. |  |  |  | field | homework |
| `homework.boxes_unreadable` | Couldn't read the words in the boxes. | The boxed text was too small or unclear to read. | Box the problem's text again, a little larger. |  | inline | homework |
| `homework.draft_too_long` | One of these is too long for a single question. |  |  |  | field | homework |
| `homework.empty_worksheet` | There is nothing to print yet. | A worksheet needs at least one question. | Add a question before printing the worksheet. |  | inline | homework |
| `homework.figure_busy` | Its figure is still being read. |  |  |  | field | homework |
| `homework.file_kind` | Send a PDF, a photo, or a text file. |  |  |  | field | homework |
| `homework.file_too_big` | That file is too big for an assignment. |  |  |  | field | homework |
| `homework.image_too_big` | Keep the image under {max} MB. |  |  |  | field | homework |
| `homework.no_boxes` | Draw a box around the problem first. |  |  |  | field | homework |
| `homework.no_drafts` | Write at least one question. |  |  |  | field | homework |
| `homework.no_figure` | This question has no figure to read. |  |  |  | field | homework |
| `homework.no_groups` | Pick at least one due date to add. |  |  |  | field | homework |
| `homework.no_homework_found` | Didn't find any homework in it. | The model read it and found no problems to do. | If the homework is there, paste just that part. |  | inline | homework |
| `homework.no_page_for_question` | This question isn't in the book, so it has no page. |  |  |  | field | homework |
| `homework.no_source` | Give a file, a web page's address, or the assignment's text. |  |  |  | field | homework |
| `homework.not_found_in_book` | Couldn't find {name} in this book. | PSet looked through {where} and didn't see it. | Show where it is on the page, or give its printed page. If it isn't from this book, paste it. |  | inline | homework |
| `homework.note_too_long` | Keep each note under {max} characters. |  |  |  | field | homework |
| `homework.nothing_to_add` | There's nothing left to add or change in those. |  |  |  | field | homework |
| `homework.page_empty` | That page has no text to read. | It may be an image, or built with scripts PSet doesn't run. | Paste its text or photograph it instead. |  | inline | homework |
| `homework.page_outside` | The book doesn't have that page. |  |  |  | field | homework |
| `homework.page_refused` | That page wouldn't open. | It answered {status}, which usually means it is behind a login. | Paste its text or photograph it instead. |  | inline | homework |
| `homework.page_unreachable` | Couldn't reach that page. | The address didn't answer, or the internet connection is down. | Check the address and the connection, then try again. |  | inline | homework |
| `homework.page_unreadable` | Couldn't read that page. | The page's answer broke off. | Try again. |  | inline | homework |
| `homework.pdf_unreadable` | That PDF couldn't be read. | PSet couldn't get any text or pages out of it. | Photograph the page, or paste the text instead. |  | inline | homework |
| `homework.question_failed` | Couldn't {step} {name}. | Something went wrong while it was being worked on. | Trying again usually works. | `retry` | inline | homework |
| `homework.read_failed` | Couldn't read the assignment. | Something went wrong while PSet was reading it. | Try again, or paste just the part with the problems. | `retry` | inline | homework |
| `homework.reading_empty` | Write at least one line. |  |  |  | field | homework |
| `homework.reading_line_too_long` | Keep each line under {max} characters. |  |  |  | field | homework |
| `homework.reading_too_long` | Keep it to {max} lines. |  |  |  | field | homework |
| `homework.reply_unreadable` | Couldn't make out the assignment's homework. | The model's answer wasn't in a form PSet could read. | Try again, or paste just the part with the problems. | `retry` | inline | homework |
| `homework.text_too_long` | That's too long for a single question. |  |  |  | field | homework |
| `homework.title_empty` | Give it a title. |  |  |  | field | homework |
| `homework.title_too_long` | Keep the title under {max} characters. |  |  |  | field | homework |
| `homework.too_many_boxes` | That's more than {max} boxes for one problem. |  |  |  | field | homework |
| `homework.too_many_drafts` | That's more than {max} questions at once. Add them in smaller batches. |  |  |  | field | homework |
| `homework.too_many_images` | A question holds at most {max} images. |  |  |  | field | homework |
| `homework.too_many_lines` | That's more than {max} lines at once. |  |  |  | field | homework |
| `homework.too_many_notes` | Keep it to {max} notes. |  |  |  | field | homework |
| `import.cancelled` | {title} was cancelled before it started. | You stopped it before PSet began. | Try again to start it. | `retry` | inline | library |
| `import.failed` | Couldn't prepare {title}. | Something went wrong while PSet was preparing it. | Try again. | `retry` | inline | library |
| `import.pages_unread` | Some pages couldn't be read. | PSet's text reader, Tesseract, failed on {count} ({list}). | Try again, or check that Tesseract works in Settings. | `retry` | inline | library |
| `import.pdf_empty` | This PDF has no pages. | The file opened but holds nothing to read. | Try a different copy of the file. |  | inline | library |
| `import.pdf_unreadable` | This PDF can't be read. | PSet couldn't open it, so it may be damaged or locked. | Try a different copy of the file. |  | inline | library |
| `import.stopped` | {title} was stopped. | You stopped it before it finished. | Try again to carry on where it left off. | `retry` | inline | library |
| `internal.data` | PSet couldn't make sense of some of its own data. | A stored or sent value wasn't in the form PSet expects. | Try again. If it keeps happening, copy the details and report it. | `retry` | inline | errs |
| `internal.database` | PSet's database didn't answer. | Reading or writing its data failed. | Try again. If it keeps happening, check the database in Settings. | `retry` | inline | errs |
| `internal.disk` | PSet couldn't read or write a file. | The disk may be full, or PSet isn't allowed to use that folder. | Free some space or check the folder's permissions, then try again. | `retry` | inline | errs |
| `internal.unexpected` | Something went wrong inside PSet. | PSet hit a problem it has no name for. | Try again. If it keeps happening, copy the details and report it. | `retry` | inline | errs |
| `key.missing` | There's no OpenRouter key yet. | PSet needs a key to read pages and write answers. | Add your OpenRouter key in Settings, under Model. | `open_settings` | inline | llm |
| `key.out_of_credit` | PSet can't use OpenRouter. | Your OpenRouter account is out of credit. | Add credit on OpenRouter, then try again. |  | inline | llm |
| `key.refused` | OpenRouter refused the key. | The key in Settings may be wrong, expired or deleted. | Check the key in Settings, then try again. | `open_settings` | inline | llm |
| `library.bad_cover` | That isn't one of the cover colours. |  |  |  | field | library |
| `library.bad_problem_form` | That isn't a way of numbering problems. |  |  |  | field | library |
| `library.bad_problem_where` | Problems sit after each section or at each chapter's end. |  |  |  | field | library |
| `library.no_ollama` | PSet can't reach Ollama. | Ollama searches your books, and it isn't answering. | Settings, under Health, says how to start it. | `open_settings` | inline | library |
| `library.not_pdf` | That isn't a PDF. |  |  |  | field | library |
| `library.run_bad_offset` | PDF page {from} can't be printed as page {printed}. |  |  |  | field | library |
| `library.run_outside` | Each PDF page has to be inside the book: 1 to {max}. |  |  |  | field | library |
| `library.runs_empty` | Say where printed page 1 is. |  |  |  | field | library |
| `library.title_empty` | A book needs a title. |  |  |  | field | library |
| `material.duplicate` | {title} is already in this course. | This is the same file as a material the course already has. | Open the one the course has. |  | inline | material |
| `material.no_address` | {title} has no web address to check. | It was uploaded, not added from the web. | Upload a new version instead. |  | inline | material |
| `material.not_pdf` | That isn't a PDF. |  |  |  | field | material |
| `material.pages_unread` | Some pages couldn't be read. | PSet's text reader, Tesseract, failed on {count} ({list}). | Try again, or check that Tesseract works in Settings. | `retry` | inline | material |
| `material.pdf_empty` | This PDF has no pages. | The file opened but holds nothing to read. | Try a different copy of the file. |  | inline | material |
| `material.pdf_unreadable` | This PDF can't be read. | PSet couldn't open it, so it may be damaged or locked. | Try a different copy of the file. |  | inline | material |
| `material.title_empty` | Give it a title. |  |  |  | field | material |
| `material.title_too_long` | Keep it under {max} characters. |  |  |  | field | material |
| `material.upload_gone` | That upload isn't there any more. | An upload is kept a day, or it was added already. | Choose the file again. |  | inline | material |
| `memory.empty` | Write what to remember. |  |  |  | field | memory |
| `memory.too_long` | Keep it to a sentence or two ({max} characters at most). |  |  |  | field | memory |
| `model.busy` | OpenRouter didn't answer properly. | OpenRouter is busy or having trouble right now. | Try again in a minute. | `retry` | inline | llm |
| `model.cut` | The model's answer stopped partway. | The connection to the model dropped while it was writing. | Trying again usually works. | `retry` | inline | llm |
| `model.rejected` | OpenRouter turned the request down. | OpenRouter refused it for a reason PSet has no name for. | Try again. If it keeps happening, copy the details and report it. | `retry` | inline | llm |
| `model.unknown` | OpenRouter doesn't know a model PSet uses. | A model PSet relies on was renamed or removed. | Check for a PSet update. | `check_update` | inline | llm |
| `model.unreachable` | PSet couldn't reach OpenRouter. | The internet connection is down, or OpenRouter didn't answer in time. | Check the internet connection, then try again. | `retry` | inline | llm |
| `place.bad` | PSet couldn't remember where you were. | The page sent a place it can't keep: {why}. | Reload the page. | `reload` | inline | place |
| `remember.duplicate` | PSet already remembers that. |  |  |  | field | remember |
| `remember.empty` | Write what to remember. |  |  |  | field | remember |
| `remember.too_long` | Keep it to a sentence or two ({max} characters at most). |  |  |  | field | remember |
| `request.foreign_origin` | PSet refused that change. | PSet takes changes only from its own page. | Make the change from PSet's own page. |  | inline | errs |
| `request.gone` | That {thing} isn't there. | It was removed, or the page is out of date. | Reload the page to see what is there now. | `reload` | inline | errs |
| `request.invalid_json` | PSet couldn't read what was sent. | The page and PSet's server are out of step, which happens after an update. | Reload the page and try again. | `reload` | inline | errs |
| `request.no_file` | No file came with the upload. |  |  |  | field | httpx |
| `request.not_found` | PSet's server doesn't have what the page asked for. | The page and the server are out of step, which happens after an update. | Reload the page. | `reload` | inline | errs |
| `request.not_local` | PSet refused that request. | PSet answers only requests addressed to this computer, as localhost. | Open PSet at http://localhost and try again. |  | inline | errs |
| `request.not_multipart` | Send the file as a multipart upload. |  |  |  | field | httpx |
| `request.stale` | That {thing} has moved on. | It isn't in the state this needs, so the page is out of date. | Reload the page to see where it stands. | `reload` | inline | errs |
| `request.too_large` | That's too much to send in one request. | A single request is limited to {limit} MB. | Send it in smaller pieces. |  | inline | errs |
| `request.unreachable` | PSet can't reach its server. | The server may have stopped, or the computer went to sleep. | Start PSet again, then try again. | `retry` | screen | errs |
| `request.upload_cut` | The upload was cut off. |  |  |  | field | httpx |
| `runner.incident_gone` | That error is no longer there. | It was resolved, or what it was about was removed. |  |  | inline | runner |
| `settings.key_empty` | Paste your OpenRouter key first. |  |  |  | field | settings |
| `settings.name_too_long` | Keep it under {max} characters. |  |  |  | field | settings |
| `settings.reset_meanwhile` | PSet was reset while the key was being tested. Save it again. |  |  |  | field | settings |
| `settings.test_failed` | Couldn't connect with that key. | PSet couldn't finish the test. | Try again in a minute. | `retry` | inline | settings |
| `spend.bad_since` | Say when to count from, as an RFC 3339 time. |  |  |  | field | spend |
| `store.already_undone` | That was already undone. | It was taken back earlier, perhaps from another tab. |  |  | inline | store |
| `store.changed_since` | That can't be undone on its own. | You changed the same thing again afterwards. | Undo the newer change first. |  | inline | store |
| `store.no_streaming` | PSet couldn't keep this page up to date. | The connection can't stream updates. | Reload the page. |  | inline | store |
| `store.not_undoable` | That can't be undone. | It made something PSet has no way to take back. |  |  | inline | store |
| `store.nothing_to_undo` | There's nothing to undo. | Nothing you did in the last week is left to take back. |  |  | inline | store |
| `store.rewritten_since` | That can't be undone any more. | PSet has worked on it since, and undoing would throw that away. |  |  | inline | store |
| `study.bad_id` | Name the stretch with an id of up to 64 characters. |  |  |  | field | study |
| `study.bad_question_id` | A question's id is up to 64 characters. |  |  |  | field | study |
| `study.bad_since` | Say when the week starts, as an RFC 3339 time. |  |  |  | field | study |
| `study.bad_times` | Say when the stretch started and ended, as RFC 3339 times. |  |  |  | field | study |
| `study.not_homework` | Only homework time is for a question. |  |  |  | field | study |
| `study.unknown_kind` | There's no activity called {kind}. |  |  |  | field | study |
| `update.already_installing` | An update is already being installed. | Another request started it a moment ago. | Wait for PSet to restart. |  | inline | update |
| `update.check_unreachable` | Couldn't look for an update. | PSet couldn't reach GitHub. | Check the internet connection, then try again. | `retry` | inline | update |
| `update.download_failed` | The update wasn't installed. | The download failed or broke off. Nothing was changed. | Check the internet connection, then try again. | `retry` | inline | update |
| `update.github_error` | Couldn't look for an update. | GitHub answered with an error (HTTP {status}). | Try again in a minute. | `retry` | inline | update |
| `update.no_program_file` | PSet can't update itself here. | PSet can't find its own program file. | Run the installer again. |  | inline | update |
| `update.no_release` | There is no published release yet. | No version of PSet has been published to update to. |  |  | inline | update |
| `update.no_release_key` | PSet can't update itself here. | This build has no release key, so it can't tell a real update from a fake one. | Install an official release. |  | inline | update |
| `update.not_for_this_computer` | The update wasn't installed. | This release has no build that runs on this computer. Nothing was changed. | Check the releases page for a build that does. |  | inline | update |
| `update.not_trusted` | The update wasn't installed. | PSet couldn't verify the download, so it threw it away. Nothing was changed. | Try again later. If it keeps happening, copy the details and report it. |  | inline | update |
| `update.not_writable` | PSet can't update itself here. | PSet can't write to {dir}, where it is installed, so it can't replace itself. | Run the installer again instead. |  | inline | update |
| `update.nothing_to_install` | There is no newer version to install. | PSet hasn't found one yet. | Check for updates first. |  | inline | update |
| `update.replace_failed` | The update wasn't installed. | PSet couldn't put the new program in place. Nothing was changed. | Make sure PSet's folder can be written to, or run the installer again. |  | inline | update |
| `update.source_build` | PSet can't update itself here. | This is a build from source. | Update it by pulling and rebuilding. |  | inline | update |
| `update.unreadable_release` | Couldn't look for an update. | GitHub's answer wasn't in a shape PSet can read. | Try again later. If it keeps happening, copy the details and report it. | `retry` | inline | update |
| `update.unsupported_system` | PSet can't update itself here. | Updating itself isn't supported on this system. | Run the installer for the new version instead. |  | inline | update |
| `webpage.bad_address` | That isn't a web page's address. |  |  |  | field | webpage |
| `webpage.cut_off` | Couldn't read that page. | The page's answer broke off. | Try again. | `retry` | inline | webpage |
| `webpage.empty` | That page has no text to read. | It may be an image, or built with scripts PSet doesn't run. | Open it in your browser, save it as a PDF and upload it. |  | inline | webpage |
| `webpage.not_a_page` | That address isn't a web page or a PDF. | PSet reads web pages and PDFs from an address. | Open it in your browser, save it as a PDF and upload it. |  | inline | webpage |
| `webpage.not_public` | PSet only opens pages on the public internet. | That address is on this computer or a private network. | Save the page as a PDF and upload it. |  | inline | webpage |
| `webpage.refused` | That page wouldn't open. | The site answered {status}. | Check the address, or save the page as a PDF and upload it. |  | inline | webpage |
| `webpage.sign_in` | That page needs you to sign in. | PSet opens pages without your account, so it only sees the sign-in page. | Open it in your browser, save it as a PDF and upload it. |  | inline | webpage |
| `webpage.too_big` | That page is too big to bring in. | PSet takes up to {max} from a web address. | Save it as a PDF and upload it. |  | inline | webpage |
| `webpage.too_many_redirects` | That page wouldn't open. | It kept sending PSet on to another address, which usually means it is behind a login. | Save the page as a PDF and upload it. |  | inline | webpage |
| `webpage.unreachable` | Couldn't reach that page. | The address didn't answer, or the internet connection is down. | Check the address and the connection, then try again. | `retry` | inline | webpage |
| `work.bad_due_date` | That isn't a date. |  |  |  | field | work |
| `work.bad_pin_page` | Give a page number from 1, or none. |  |  |  | field | work |
| `work.bad_reveal` | There's no help step called {stage}. |  |  |  | field | work |
| `work.draft_too_long` | Keep each question under {max} characters. |  |  |  | field | work |
| `work.edit_many_problems` | Name one problem here. Add the others as problems of their own. |  |  |  | field | work |
| `work.no_drafts` | Write at least one question. |  |  |  | field | work |
| `work.no_groups` | Pick at least one due date to add. |  |  |  | field | work |
| `work.no_homework_found` | Didn't find any homework in it. | The model read it and found no problems to do. | If the homework is there, upload just the pages with it. |  | inline | work |
| `work.not_found` | Couldn't find {name}. | PSet looked in the course's textbooks and earlier assignments and didn't see it. | Show where it is on the page, give its printed page, or write it out. |  | inline | work |
| `work.note_too_long` | Keep each note under {max} characters. |  |  |  | field | work |
| `work.nothing_to_add` | There's nothing left to add or change in those. |  |  |  | field | work |
| `work.pdf_unreadable` | That PDF couldn't be read. | PSet couldn't get any text or pages out of it. | Upload a clearer copy of the sheet. |  | inline | work |
| `work.reply_unreadable` | Couldn't make out the assignment's homework. | The model's answer wasn't in a form PSet could read. | Try again. | `retry` | inline | work |
| `work.title_empty` | Give it a title. |  |  |  | field | work |
| `work.title_too_long` | Keep the title under {max} characters. |  |  |  | field | work |
| `work.too_many_drafts` | That's more than {max} questions at once. Add them in smaller batches. |  |  |  | field | work |
| `work.too_many_notes` | Keep it to {max} notes. |  |  |  | field | work |
