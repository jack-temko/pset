package work

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/pdf"
)

// Worksheet is a set as a PDF to print (track 5b), the old worksheet's
// layout: each problem still there, one to a sheet, as its words cropped
// from the page it was found on, with its figures; a problem not found (or
// not looked up) as its statement, else the student's own words. Nothing
// revealed. Cropping reads the pages, so it is made on request, not kept.
func (s *Service) Worksheet(ctx context.Context, setID string) ([]byte, error) {
	d, err := s.Detail(ctx, setID)
	if err != nil {
		return nil, err
	}
	statements := map[string][]doc.Run{}
	for _, f := range d.Finds {
		statements[f.QuestionID] = f.Statement
	}
	var ps []homework.SheetProblem
	for i, q := range d.Questions {
		sp := homework.SheetProblem{Position: i + 1, Label: q.Label, Statement: statements[q.ID]}
		if len(sp.Statement) == 0 {
			sp.Statement = []doc.Run{{T: q.Text}}
		}
		p, ok, err := s.placedFind(ctx, q.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			// One problem that can't be cropped (its material removed, a
			// page that won't render) prints as its words: the rest of the
			// set still prints. A cause the student must fix fails it.
			if err := s.crops(ctx, p, &sp); err != nil {
				if kind, _ := errs.KindOf(err); ctx.Err() != nil || kind == errs.KindPassing || kind == errs.KindWaitingOnYou {
					return nil, err
				}
				slog.Warn("worksheet: printing a problem as its words", "question", q.ID, "err", err)
				sp.PageName, sp.Words, sp.Figures = "", nil, nil
			}
		}
		if q.Find && !ok && len(statements[q.ID]) == 0 {
			sp.Note = "Not found in your materials yet: as you wrote it."
		}
		if sp.Label == "" && ok {
			sp.Label = labelOf(d.Finds, q.ID)
		}
		ps = append(ps, sp)
	}
	return homework.Worksheet(d.Set.Title, d.Set.Due, ps)
}

// crops are a found problem's words and figures, cropped from its page.
func (s *Service) crops(ctx context.Context, p placed, sp *homework.SheetProblem) error {
	lib := s.c.Materials.Books()
	book, err := lib.Book(ctx, p.versionID)
	if err != nil {
		return err
	}
	sp.PageName = book.Pages.Name(p.page)
	for _, b := range p.boxes {
		if b.Kind != BoxKindText {
			continue
		}
		img, err := homework.CropFigure(ctx, lib, p.versionID, b.Page, pdf.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, homework.FigureWidth)
		if err != nil {
			return err
		}
		sp.Words = append(sp.Words, img)
	}
	for _, f := range p.figures {
		img, err := homework.CropFigure(ctx, lib, p.versionID, f.PageOf(p.page), f.Rect, homework.FigureWidth)
		if err != nil {
			return err
		}
		sp.Figures = append(sp.Figures, img)
	}
	return nil
}

// labelOf is a question's find's printed label.
func labelOf(finds []Find, questionID string) string {
	for _, f := range finds {
		if f.QuestionID == questionID {
			return f.Label
		}
	}
	return ""
}

func (s *Service) worksheetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sets/{id}/worksheet", httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		b, err := s.Worksheet(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="worksheet.pdf"`)
		w.Header().Set("Cache-Control", "no-cache")
		httpx.Write(w, b)
		return nil
	}))
}
