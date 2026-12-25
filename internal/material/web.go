package material

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/execx"
	"github.com/jackt/pset/internal/library"
	"github.com/jackt/pset/internal/webpage"
)

// How a material arrives (an upload, a web address) is apart from what it
// is (a PDF, a page's HTML): both arrive as an Adopted file, and from there
// on nothing asks which it was but the check of its address (ideas/material-
// sources-grill.md, D1 and D8).

// What a version was read from (versions.format).
const (
	formatPDF  = "pdf"
	formatHTML = "html"
)

// Bring brings a material's file in from where the student says it is: a
// staged upload, or a web address. Exactly one.
func (s *Service) Bring(ctx context.Context, uploadID, url string) (*Adopted, error) {
	switch {
	case uploadID != "" && url != "":
		return nil, errs.InvalidJSON.Wrap(errors.New("material: an upload and an address both"))
	case url != "":
		return s.fetch(ctx, url)
	}
	return s.Adopt(uploadID)
}

// Again brings in what a material is now: the staged upload given, or, with
// none, what its web address gives.
func (s *Service) Again(ctx context.Context, materialID, uploadID string) (*Adopted, error) {
	m, err := s.get(ctx, materialID)
	switch {
	case err != nil:
		return nil, err
	case m.RemovedAt != "":
		return nil, errs.Gone.New("thing", "material")
	case uploadID != "":
		return s.Adopt(uploadID)
	case m.URL == "":
		return nil, noAddress.New("title", m.Title)
	}
	return s.fetch(ctx, m.URL)
}

// fetch opens a web address and keeps what it gives as a version's file: a
// PDF as it is, a page as a PDF of its text. It runs before the write, so an
// address with nothing usable changes nothing (D9).
func (s *Service) fetch(ctx context.Context, address string) (*Adopted, error) {
	address, err := webpage.Address(address)
	if err != nil {
		return nil, err
	}
	page, err := s.c.Web.Get(ctx, address)
	if err != nil {
		return nil, err
	}
	a := &Adopted{ID: uuid.NewString(), VersionID: uuid.NewString(), s: s, url: address, title: page.Name, format: formatHTML}
	file, hash := page.PDF, sha256.New()
	if file != nil {
		a.title, a.format = library.FilenameTitle(page.Name), formatPDF
		hash.Write(file)
	} else {
		var pdf bytes.Buffer
		if err := webpage.WritePDF(&pdf, page.Name, page.Lines); err != nil {
			return nil, err
		}
		file = pdf.Bytes()
		// The text alone says whether the page changed: not its scripts,
		// nor how PSet writes the file.
		for _, l := range page.Lines {
			hash.Write([]byte(l.Text + "\n"))
		}
	}
	a.st = staging{Name: page.Name, Hash: hex.EncodeToString(hash.Sum(nil))}
	if err := os.MkdirAll(s.filesDir(), 0o700); err != nil {
		return nil, errs.Disk.Wrap(err)
	}
	if err := os.WriteFile(s.path(a.VersionID), file, 0o600); err != nil {
		a.Settle(err)
		return nil, errs.Disk.Wrap(err)
	}
	if page.PDF != nil {
		if err := s.opens(ctx, s.path(a.VersionID)); err != nil {
			a.Settle(err)
			return nil, err
		}
	}
	return a, nil
}

// openTime is how long a PDF from the web may take to be opened.
const openTime = 30 * time.Second

// opens says whether a PDF can be read, as its import will read it. An
// upload is opened in its import, where a file that won't open can be seen
// and tried again; an address's may be about to replace a version that does.
func (s *Service) opens(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, openTime)
	defer cancel()
	meta, err := s.c.Tools.Metadata(ctx, path)
	if err == nil && meta.PageCount <= 0 {
		return pdfEmpty.New().OnField("url")
	}
	if err == nil {
		_, err = s.c.Tools.Text(ctx, path)
	}
	if errors.Is(err, execx.ErrNotInstalled) {
		return nil // the import waits on the reader, and says which is missing
	}
	if err != nil {
		return pdfUnreadable.Wrap(err).OnField("url")
	}
	return nil
}

// check opens a web material's address again and moves the material to what
// it gives now, when that changed.
func (s *Service) check(ctx context.Context, do *action.Do, in Check) error {
	up, err := s.Again(ctx, in.ID, "")
	if err != nil {
		return err
	}
	err = do.Write(ctx, change.ResourceMaterial, in.ID, func(tx *sql.Tx) error { return up.Replace(ctx, tx, in.ID) })
	up.Settle(err)
	return err
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// known is the course's material from the same web address, the oldest; ""
// for none, or for an upload. A slash at the end makes no difference (A3).
func (a *Adopted) known(ctx context.Context, q queryer, courseID string) (string, error) {
	if a.url == "" {
		return "", nil
	}
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM materials WHERE course_id = ? AND url != '' AND rtrim(url, '/') = rtrim(?, '/') AND removed_at = ''
		ORDER BY added_at, id LIMIT 1`, courseID, a.url).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, errs.Database.Of(err)
}

// becomes is the material Insert will make it: a new one, or the one the
// course has from its address.
func (a *Adopted) becomes(ctx context.Context, q queryer, courseID string) (string, error) {
	id, err := a.known(ctx, q, courseID)
	if id == "" {
		id = a.ID
	}
	return id, err
}
