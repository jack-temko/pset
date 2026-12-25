package turn

import (
	"net/http"

	"github.com/jackt/pset/internal/errs"
)

// What sending a question or a picture is refused for, beside the old
// tutor's (ask.EmptyQuestion and the like).
var (
	stillAnswering = errs.Define(errs.Entry{
		ID:     "turn.still_answering",
		Kind:   errs.KindCant,
		What:   "Ask is still answering.",
		Why:    "It answers one question at a time in a course.",
		Fix:    "Stop it, or wait until it is done.",
		Status: http.StatusConflict,
	})
	tooManyImages = errs.Define(errs.Entry{
		ID:    "turn.too_many_images",
		Kind:  errs.KindYourInput,
		What:  "Send {max} pictures at most with a question.",
		Scope: errs.ScopeField,
	})
	notAnImage = errs.Define(errs.Entry{
		ID:    "turn.not_an_image",
		Kind:  errs.KindYourInput,
		What:  "That isn't a picture PSet can read.",
		Fix:   "Send a PNG, JPEG, GIF or WebP.",
		Scope: errs.ScopeField,
	})
	imageTooLarge = errs.Define(errs.Entry{
		ID:    "turn.image_too_large",
		Kind:  errs.KindYourInput,
		What:  "That picture is too large.",
		Fix:   "Send one under 20 MB and 50 megapixels.",
		Scope: errs.ScopeField,
	})
)
