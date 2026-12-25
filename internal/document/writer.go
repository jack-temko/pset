package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/jackt/pset/internal/change"
	"github.com/jackt/pset/internal/doc"
	"github.com/jackt/pset/internal/errs"
)

// Writer writes one document from a model's streamed reply: feed it the
// text, and each block is checked, repaired, saved as it is finished and
// sent to the page as it is written. Not safe for concurrent use.
//
// The row is left as it was until the first new block is whole, so a guide
// being written again keeps showing the old one until there is something to
// replace it, and keeps it if nothing ever comes. A step run again starts a
// new Writer, whose blocks replace what the last run left.
//
// Saves outlive ctx: a step cut short keeps what it had written.
type Writer struct {
	s      *Service
	ctx    context.Context
	id     string
	parser *doc.Parser
	saved  bool // this writer has saved a block
	quiet  bool // Finalize: blocks land out of order, so none is sent
}

// Write starts writing the document. ctx bounds the parser's repair calls.
func (s *Service) Write(ctx context.Context, id string, opt doc.Options) *Writer {
	w := &Writer{s: s, ctx: ctx, id: id}
	w.parser = doc.NewParser(ctx, opt, doc.Handler{
		BlockStart: func(typ string) {
			s.store.Publish(change.EventBlockStart, change.BlockStart{DocumentID: id, Index: w.Len(), Type: typ})
		},
		Text: func(runs []doc.Run) {
			s.store.Publish(change.EventBlockText, change.BlockText{DocumentID: id, Index: w.Len(), Runs: runs})
		},
		Repairing: func(typ string) {
			if !w.quiet {
				s.store.Publish(change.EventBlockRepairing, change.BlockRepairing{DocumentID: id, Index: w.Len(), Type: typ})
			}
		},
		Block: func(b doc.Block, failed bool) {
			if w.quiet {
				return
			}
			event := change.EventBlock
			if failed {
				event = change.EventBlockFailed
			}
			// The parser holds it already: it is the last one.
			s.store.Publish(event, change.BlockDone{DocumentID: id, Index: w.Len() - 1, Block: b})
			// A save that fails is logged: the next one, or Done, writes
			// the same blocks and more.
			if err := w.save(StateWriting, w.parser.Blocks(), nil); err != nil {
				slog.Warn("document: save a block", "document", id, "err", err)
			}
		},
	})
	return w
}

// Feed takes the reply's text as it streams.
func (w *Writer) Feed(chunk string) { w.parser.Feed(chunk) }

// Finish ends the reply: the last line settles, and a block it ended inside
// is kept as its source. Call it however the reply ended.
func (w *Writer) Finish() { w.parser.Finish() }

// Reset forgets what was written so far, for a guide's round that ended in
// tool calls: it was said on the way, not the guide.
func (w *Writer) Reset() {
	w.parser.Reset()
	if !w.saved {
		return
	}
	if err := w.save(StateWriting, nil, nil); err != nil {
		slog.Warn("document: forget a round's blocks", "document", w.id, "err", err)
	}
}

// Finalize runs a guide's whole-document checks once it is written: a hint
// missing, or a part with no answer, is written by a call each and put in
// its place. The page reads the document again when they are saved (Set or
// Done).
func (w *Writer) Finalize() {
	w.quiet = true
	defer func() { w.quiet = false }()
	w.parser.Finalize()
}

// Blocks is what has been written so far.
func (w *Writer) Blocks() []doc.Block { return w.parser.Blocks() }

// Len is how many blocks have been written: where what comes next goes
// (turn.ToolUse's After).
func (w *Writer) Len() int { return len(w.parser.Blocks()) }

// Failed is how many blocks are kept as their source, because repair could
// not make them valid.
func (w *Writer) Failed() int { return w.parser.Failed() }

// Repairs is how many repair calls were made.
func (w *Writer) Repairs() int { return w.parser.RepairCalls() }

// Done ends the document whole, with what was written. Its saved rounds are
// done with.
func (w *Writer) Done() error { return w.save(StateDone, w.parser.Blocks(), nil) }

// Stop ends it before it was whole (it failed, or the student stopped it),
// keeping what was written. Not for a step cut short by PSet closing or its
// subject removed: that one runs again, and stays being written until then.
// One written before, that this writer never got
// as far as replacing, stands as it was.
func (w *Writer) Stop() error {
	if w.saved || w.Len() > 0 {
		return w.save(StateStopped, w.parser.Blocks(), nil)
	}
	return w.s.store.Write(context.WithoutCancel(w.ctx), change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE documents SET state = 'stopped' WHERE id = ? AND state = 'writing'`, w.id)
		return errs.Database.Of(err)
	})
}

func (w *Writer) save(state State, blocks []doc.Block, corrected []int) error {
	err := w.s.Set(context.WithoutCancel(w.ctx), w.id, state, blocks, corrected)
	w.saved = w.saved || err == nil
	return err
}

// Set writes a whole document at once: its blocks, its state, and which
// blocks a check corrected after they could have been read. The page reads
// it again. One done forgets its rounds.
func (s *Service) Set(ctx context.Context, id string, state State, blocks []doc.Block, corrected []int) error {
	b, err := json.Marshal(append([]doc.Block{}, blocks...))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	slices.Sort(corrected)
	c, err := json.Marshal(append([]int{}, corrected...))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	return s.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET blocks = ?1, state = ?2, corrected = ?3,
			rounds = CASE ?2 WHEN 'done' THEN '[]' ELSE rounds END WHERE id = ?4`, string(b), string(state), string(c), id)
		return errs.Database.Of(err)
	})
}
