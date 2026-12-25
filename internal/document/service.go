package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/errs"
	"github.com/jackt/pset/internal/httpx"
	"github.com/jackt/pset/internal/store"
)

// Service reads and writes documents on the store.
type Service struct{ store *store.Store }

// New is the documents of s.
func New(s *store.Store) *Service { return &Service{store: s} }

// Create makes the owner's document inside a store write, empty and being
// written, and gives its id; one the owner has already is that one, left as
// it is. The owner is a question (its guide) or a turn (its answer), and has
// one.
func Create(ctx context.Context, tx *sql.Tx, owner change.Resource, ownerID string) (string, error) {
	if _, err := tx.ExecContext(ctx, `INSERT INTO documents (id, owner_kind, owner_id) VALUES (?, ?, ?)
		ON CONFLICT (owner_kind, owner_id) DO NOTHING`, uuid.NewString(), string(owner), ownerID); err != nil {
		return "", errs.Database.Wrap(err)
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM documents WHERE owner_kind = ? AND owner_id = ?`, string(owner), ownerID).Scan(&id)
	return id, errs.Database.Of(err)
}

// Get is a document whose owner is still there: Gone once the question or
// turn (or what holds it) is removed.
func (s *Service) Get(ctx context.Context, id string) (Document, error) {
	return s.one(ctx, `d.id = ? AND `+store.Visible(change.ResourceDocument, "d.id"), id)
}

// Of is the owner's document, whether or not the owner is removed; ok is
// false when it has none yet.
func (s *Service) Of(ctx context.Context, owner change.Resource, ownerID string) (d Document, ok bool, err error) {
	d, err = s.one(ctx, `d.owner_kind = ? AND d.owner_id = ?`, string(owner), ownerID)
	if errors.Is(err, errs.Gone) {
		return Document{}, false, nil
	}
	return d, err == nil, err
}

func (s *Service) one(ctx context.Context, where string, args ...any) (Document, error) {
	var d Document
	var blocks, corrected string
	err := s.store.DB.QueryRowContext(ctx, `SELECT d.id, d.seq, d.owner_kind, d.owner_id, d.blocks, d.state, d.corrected
		FROM documents d WHERE `+where, args...).Scan(&d.ID, &d.Seq, &d.OwnerKind, &d.OwnerID, &blocks, &d.State, &corrected)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Document{}, errs.Gone.New("thing", "document")
	case err != nil:
		return Document{}, errs.Database.Wrap(err)
	}
	if err := errors.Join(json.Unmarshal([]byte(blocks), &d.Blocks), json.Unmarshal([]byte(corrected), &d.Corrected)); err != nil {
		return Document{}, errs.Data.Wrap(err)
	}
	return d, nil
}

// SaveRounds keeps the model's rounds so far (its tool calls and what they
// gave), so a document cut short by a restart is carried on rather than
// thought through again. rounds is any JSON; the page never sees it.
func (s *Service) SaveRounds(ctx context.Context, id string, rounds any) error {
	raw, err := json.Marshal(rounds)
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return s.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET rounds = ? WHERE id = ?`, string(raw), id)
		return errs.Database.Of(err)
	})
}

// Rounds reads the saved rounds into dst: an empty list once the document
// is done.
func (s *Service) Rounds(ctx context.Context, id string, dst any) error {
	var raw string
	if err := s.store.DB.QueryRowContext(ctx, `SELECT rounds FROM documents WHERE id = ?`, id).Scan(&raw); err != nil {
		return errs.Database.Wrap(err)
	}
	return errs.Data.Of(json.Unmarshal([]byte(raw), dst))
}

// Routes mounts the read.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/documents/{id}", httpx.Reply(func(r *http.Request) (Document, error) {
		return s.Get(r.Context(), r.PathValue("id"))
	}))
}
