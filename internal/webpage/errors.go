package webpage

import (
	"net/http"

	"github.com/jackt/pset/internal/errs"
)

// What bringing a web address in fails with, said under the address: the
// old homework's words where it had them. None of them changes anything
// (ideas/material-sources-grill.md, D9).
var (
	BadAddress = errs.Define(errs.Entry{
		ID:    "webpage.bad_address",
		Kind:  errs.KindYourInput,
		What:  "That isn't a web page's address.",
		Scope: errs.ScopeField,
	})
	NotPublic = errs.Define(errs.Entry{
		ID:     "webpage.not_public",
		Kind:   errs.KindCant,
		What:   "PSet only opens pages on the public internet.",
		Why:    "That address is on this computer or a private network.",
		Fix:    "Save the page as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	Unreachable = errs.Define(errs.Entry{
		ID:     "webpage.unreachable",
		Kind:   errs.KindCant,
		What:   "Couldn't reach that page.",
		Why:    "The address didn't answer, or the internet connection is down.",
		Fix:    "Check the address and the connection, then try again.",
		Action: errs.ActionRetry,
		Status: http.StatusBadGateway,
	})
	TooManyRedirects = errs.Define(errs.Entry{
		ID:     "webpage.too_many_redirects",
		Kind:   errs.KindCant,
		What:   "That page wouldn't open.",
		Why:    "It kept sending PSet on to another address, which usually means it is behind a login.",
		Fix:    "Save the page as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	Refused = errs.Define(errs.Entry{
		ID:     "webpage.refused",
		Kind:   errs.KindCant,
		What:   "That page wouldn't open.",
		Why:    "The site answered {status}.",
		Fix:    "Check the address, or save the page as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	SignIn = errs.Define(errs.Entry{
		ID:     "webpage.sign_in",
		Kind:   errs.KindCant,
		What:   "That page needs you to sign in.",
		Why:    "PSet opens pages without your account, so it only sees the sign-in page.",
		Fix:    "Open it in your browser, save it as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	CutOff = errs.Define(errs.Entry{
		ID:     "webpage.cut_off",
		Kind:   errs.KindCant,
		What:   "Couldn't read that page.",
		Why:    "The page's answer broke off.",
		Fix:    "Try again.",
		Action: errs.ActionRetry,
		Status: http.StatusBadGateway,
	})
	TooBig = errs.Define(errs.Entry{
		ID:     "webpage.too_big",
		Kind:   errs.KindCant,
		What:   "That page is too big to bring in.",
		Why:    "PSet takes up to {max} from a web address.",
		Fix:    "Save it as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	NotAPage = errs.Define(errs.Entry{
		ID:     "webpage.not_a_page",
		Kind:   errs.KindCant,
		What:   "That address isn't a web page or a PDF.",
		Why:    "PSet reads web pages and PDFs from an address.",
		Fix:    "Open it in your browser, save it as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
	Empty = errs.Define(errs.Entry{
		ID:     "webpage.empty",
		Kind:   errs.KindCant,
		What:   "That page has no text to read.",
		Why:    "It may be an image, or built with scripts PSet doesn't run.",
		Fix:    "Open it in your browser, save it as a PDF and upload it.",
		Status: http.StatusUnprocessableEntity,
	})
)
