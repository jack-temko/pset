package work

import "github.com/jackt/pset/internal/errs"

// What the student's typing is refused for, said under the field: the old
// homework's words, under the work's ids.
var (
	// notFound is a find that looked everywhere it could: the student points
	// it out, gives its page, or writes it out.
	notFound = errs.Define(errs.Entry{
		ID:   "work.not_found",
		Kind: errs.KindCant,
		What: "Couldn't find {name}.",
		Why:  "PSet looked in the course's textbooks and earlier assignments and didn't see it.",
		Fix:  "Show where it is on the page, give its printed page, or write it out.",
	})
	// checkFailed is a guide's check that couldn't run: the guide is said to
	// be unchecked rather than passed off as checked.
	checkFailed = errs.Define(errs.Entry{
		ID:     "work.check_failed",
		What:   "Couldn't check the answers for {name}.",
		Why:    "The check that solves it apart didn't finish. The guide is there, unchecked.",
		Fix:    "Try again.",
		Action: errs.ActionRetry,
	})
	// guideBlocked is a guide asked for again while the problem's find or
	// its figures' reading failed: that failure says what is wrong, and the
	// guide could only wait behind it.
	guideBlocked = errs.Define(errs.Entry{
		ID:   "work.guide_blocked",
		Kind: errs.KindYourInput,
		What: "Can't write the guide for {name} yet.",
		Why:  "PSet couldn't find the problem or read its figures.",
		Fix:  "Correct the problem or try that again first.",
	})
	readingEmpty = errs.Define(errs.Entry{
		ID:    "work.reading_empty",
		Kind:  errs.KindYourInput,
		What:  "Write at least one line.",
		Scope: errs.ScopeField,
	})
	readingLineTooLong = errs.Define(errs.Entry{
		ID:    "work.reading_line_too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep each line under {max} characters.",
		Scope: errs.ScopeField,
	})
	readingTooLong = errs.Define(errs.Entry{
		ID:    "work.reading_too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep it to {max} lines.",
		Scope: errs.ScopeField,
	})
	titleEmpty = errs.Define(errs.Entry{
		ID:    "work.title_empty",
		Kind:  errs.KindYourInput,
		What:  "Give it a title.",
		Scope: errs.ScopeField,
	})
	titleTooLong = errs.Define(errs.Entry{
		ID:    "work.title_too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep the title under {max} characters.",
		Scope: errs.ScopeField,
	})
	badDueDate = errs.Define(errs.Entry{
		ID:    "work.bad_due_date",
		Kind:  errs.KindYourInput,
		What:  "That isn't a date.",
		Scope: errs.ScopeField,
	})
	draftTooLong = errs.Define(errs.Entry{
		ID:    "work.draft_too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep each question under {max} characters.",
		Scope: errs.ScopeField,
	})
	editManyProblems = errs.Define(errs.Entry{
		ID:    "work.edit_many_problems",
		Kind:  errs.KindYourInput,
		What:  "Name one problem here. Add the others as problems of their own.",
		Scope: errs.ScopeField,
	})
	badPinPage = errs.Define(errs.Entry{
		ID:    "work.bad_pin_page",
		Kind:  errs.KindYourInput,
		What:  "Give a page number from 1, or none.",
		Scope: errs.ScopeField,
	})
	noDrafts = errs.Define(errs.Entry{
		ID:    "work.no_drafts",
		Kind:  errs.KindYourInput,
		What:  "Write at least one question.",
		Scope: errs.ScopeField,
	})
	tooManyDrafts = errs.Define(errs.Entry{
		ID:    "work.too_many_drafts",
		Kind:  errs.KindYourInput,
		What:  "That's more than {max} questions at once. Add them in smaller batches.",
		Scope: errs.ScopeField,
	})
	badReveal = errs.Define(errs.Entry{
		ID:    "work.bad_reveal",
		Kind:  errs.KindYourInput,
		What:  "There's no help step called {stage}.",
		Scope: errs.ScopeField,
	})
	noteTooLong = errs.Define(errs.Entry{
		ID:    "work.note_too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep each note under {max} characters.",
		Scope: errs.ScopeField,
	})
	tooManyNotes = errs.Define(errs.Entry{
		ID:    "work.too_many_notes",
		Kind:  errs.KindYourInput,
		What:  "Keep it to {max} notes.",
		Scope: errs.ScopeField,
	})
	pdfUnreadable = errs.Define(errs.Entry{
		ID:   "work.pdf_unreadable",
		What: "That PDF couldn't be read.",
		Why:  "PSet couldn't get any text or pages out of it.",
		Fix:  "Upload a clearer copy of the sheet.",
	})
	replyUnreadable = errs.Define(errs.Entry{
		ID:     "work.reply_unreadable",
		What:   "Couldn't make out the assignment's homework.",
		Why:    "The model's answer wasn't in a form PSet could read.",
		Fix:    "Try again.",
		Action: errs.ActionRetry,
	})
	noHomeworkFound = errs.Define(errs.Entry{
		ID:   "work.no_homework_found",
		What: "Didn't find any homework in it.",
		Why:  "The model read it and found no problems to do.",
		Fix:  "If the homework is there, upload just the pages with it.",
	})
	noGroups = errs.Define(errs.Entry{
		ID:    "work.no_groups",
		Kind:  errs.KindYourInput,
		What:  "Pick at least one due date to add.",
		Scope: errs.ScopeField,
	})
	nothingToAdd = errs.Define(errs.Entry{
		ID:    "work.nothing_to_add",
		Kind:  errs.KindYourInput,
		What:  "There's nothing left to add or change in those.",
		Scope: errs.ScopeField,
	})
)
