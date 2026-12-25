package work

import (
	"context"
	"net/http"

	"github.com/jackt/pset/internal/doc"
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
	lib := s.c.Materials.Books()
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
			book, err := lib.Book(ctx, p.versionID)
			if err != nil {
				return nil, err
			}
			sp.PageName = book.Pages.Name(p.page)
			for _, b := range p.boxes {
				if b.Kind != BoxKindText {
					continue
				}
				img, err := homework.CropFigure(ctx, lib, p.versionID, b.Page, pdf.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, homework.FigureWidth)
				if err != nil {
					return nil, err
				}
				sp.Words = append(sp.Words, img)
			}
			for _, f := range p.figures {
				img, err := homework.CropFigure(ctx, lib, p.versionID, f.PageOf(p.page), f.Rect, homework.FigureWidth)
				if err != nil {
					return nil, err
				}
				sp.Figures = append(sp.Figures, img)
			}
		}
		if sp.Label == "" && ok {
			sp.Label = labelOf(d.Finds, q.ID)
		}
		ps = append(ps, sp)
	}
	return homework.Worksheet(d.Set.Title, d.Set.Due, ps)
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
