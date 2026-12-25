package remember

import "github.com/jackt/pset/internal/errs"

// What a memory's text is refused for, said under the field.
var (
	textEmpty = errs.Define(errs.Entry{
		ID:    "remember.empty",
		Kind:  errs.KindYourInput,
		What:  "Write what to remember.",
		Scope: errs.ScopeField,
	})
	textTooLong = errs.Define(errs.Entry{
		ID:    "remember.too_long",
		Kind:  errs.KindYourInput,
		What:  "Keep it to a sentence or two ({max} characters at most).",
		Scope: errs.ScopeField,
	})
	duplicate = errs.Define(errs.Entry{
		ID:    "remember.duplicate",
		Kind:  errs.KindYourInput,
		What:  "PSet already remembers that.",
		Scope: errs.ScopeField,
	})
)
