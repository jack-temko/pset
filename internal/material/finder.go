package material

import (
	"context"

	"github.com/jackt/pset/internal/cleanup"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/homework"
	"github.com/jackt/pset/internal/library"
	"github.com/jackt/pset/internal/pagenum"
)

// Books is the material versions as the old finder reads books
// (homework.Library), a book's id being a version's: a find looks in one
// version, and stays on it when a newer one comes.
func (s *Service) Books() homework.Library { return books{s} }

type books struct{ s *Service }

// Book is a version as a book: its title, pages, numbering and contents.
func (b books) Book(ctx context.Context, versionID string) (homework.Book, error) {
	m, err := b.s.version(ctx, versionID)
	if err != nil {
		return homework.Book{}, err
	}
	out := homework.Book{ID: versionID, Title: m.Title, PageCount: m.PageCount, Pages: pagenum.New(m.PageRuns)}
	if m.Problems != nil {
		out.Problems = *m.Problems
	}
	rows, err := b.s.c.Store.DB.QueryContext(ctx, `SELECT level, title, page, end_page FROM sections
		WHERE version_id = ? AND position >= 0 ORDER BY position`, versionID)
	if err != nil {
		return homework.Book{}, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	var secs []library.Section
	for rows.Next() {
		var sec library.Section
		if err := rows.Scan(&sec.Level, &sec.Title, &sec.StartPage, &sec.EndPage); err != nil {
			return homework.Book{}, errs.Database.Wrap(err)
		}
		secs = append(secs, sec)
	}
	if err := rows.Err(); err != nil {
		return homework.Book{}, errs.Database.Wrap(err)
	}
	out.Parts = library.PartsOf(secs)
	return out, nil
}

func (b books) Search(ctx context.Context, versionID, query string, k int) ([]int, error) {
	return b.s.Search(ctx, versionID, query, k)
}

func (b books) PageText(ctx context.Context, versionID string, page int) (string, error) {
	return b.s.PageText(ctx, versionID, page)
}

// PageTexts is every page's text, in order, "" for a page with none.
func (b books) PageTexts(ctx context.Context, versionID string) ([]string, error) {
	m, err := b.s.version(ctx, versionID)
	if err != nil {
		return nil, err
	}
	out := make([]string, m.PageCount)
	rows, err := b.s.c.Store.DB.QueryContext(ctx, `SELECT number, text FROM pages WHERE version_id = ?`, versionID)
	if err != nil {
		return nil, errs.Database.Wrap(err)
	}
	defer cleanup.Close(rows)
	for rows.Next() {
		var n int
		var text string
		if err := rows.Scan(&n, &text); err != nil {
			return nil, errs.Database.Wrap(err)
		}
		if n >= 1 && n <= len(out) {
			out[n-1] = text
		}
	}
	return out, errs.Database.Of(rows.Err())
}

func (b books) PageJPEG(ctx context.Context, versionID string, page, width int) ([]byte, error) {
	return b.s.PageImage(ctx, versionID, page, width)
}
