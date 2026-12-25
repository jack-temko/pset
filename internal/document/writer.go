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
// The rule for writing again: the blocks already saved stay, and nothing new
// is sent, until the new document has a whole block that could be read (not
// one kept as its source), and Reset, or an end before that, leaves or puts
// back what was there. A whole document (done) being replaced is kept on the
// row until the new one is done, so any other end, in this run or a later
// one (PSet closing or dying part way), puts it back: a rewrite never costs
// the document it was to replace. With no whole one before, what the last
// run left is what was there.
//
// Saves outlive ctx: a step cut short keeps what it had written.
type Writer struct {
	s      *Service
	ctx    context.Context
	id     string
	parser *doc.Parser
	quiet  bool // Finalize: blocks land out of order, so none is sent
	saved  bool // the row holds this writer's blocks
	before kept // what the row held before them
	with   func(tx *sql.Tx) error
}

// kept is what a Writer puts back: the whole document an earlier run had
// begun to replace, else the row as it found it.
type kept struct {
	state, blocks, corrected string
}

// any says whether there are blocks to keep.
func (k kept) any() bool { return k.blocks != "[]" }

// whole says whether they are a whole document's.
func (k kept) whole() bool { return k.any() && k.state == string(StateDone) }

// putBack is SQL that makes the row what kept holds, its rounds left alone.
const putBack = `UPDATE documents SET blocks = ?, state = ?, corrected = ?, previous = '' WHERE id = ?`

// Write starts writing the document. ctx bounds the parser's repair calls.
func (s *Service) Write(ctx context.Context, id string, opt doc.Options) *Writer {
	w := &Writer{s: s, ctx: ctx, id: id}
	if err := w.look(s.store.DB); err != nil {
		// Sent or not is all this decides: the first save looks again.
		slog.Warn("document: look at what is there", "document", id, "err", err)
	}
	w.parser = doc.NewParser(ctx, opt, doc.Handler{
		BlockStart: func(typ string) {
			if w.holds() {
				return
			}
			s.store.Publish(change.EventBlockStart, change.BlockStart{DocumentID: id, Index: w.Len(), Type: typ})
		},
		Text: func(runs []doc.Run) {
			if w.holds() {
				return
			}
			s.store.Publish(change.EventBlockText, change.BlockText{DocumentID: id, Index: w.Len(), Runs: runs})
		},
		Repairing: func(typ string) {
			if !w.quiet && !w.holds() {
				s.store.Publish(change.EventBlockRepairing, change.BlockRepairing{DocumentID: id, Index: w.Len(), Type: typ})
			}
		},
		Block: func(doc.Block, bool) {
			if w.quiet || w.holds() {
				return
			}
			// The parser holds it already: it is the last one. The first
			// that replaces older blocks goes with any held back before it
			// (kept as their source), or the page would show it under them.
			from := w.Len() - 1
			if !w.saved && w.before.any() {
				from = 0
			}
			for i, b := range w.parser.Blocks()[from:] {
				event := change.EventBlock
				if doc.TypeOf(b) == doc.TypeRaw {
					event = change.EventBlockFailed
				}
				s.store.Publish(event, change.BlockDone{DocumentID: id, Index: from + i, Block: b})
			}
			// A save that fails is logged: the next one, or Done, writes
			// the same blocks and more.
			if err := w.save(StateWriting, w.parser.Blocks()); err != nil {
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
// tool calls: it was said on the way, not the guide. What was there before
// is put back.
func (w *Writer) Reset() {
	w.parser.Reset()
	if !w.saved {
		return
	}
	back := w.before
	if !back.any() {
		back = kept{state: string(StateWriting), blocks: "[]", corrected: "[]"}
	}
	err := w.write(func(tx *sql.Tx) error {
		// Not Save, which ends a done document's rounds: this one is still
		// being written from them.
		_, err := tx.Exec(putBack, back.blocks, back.state, back.corrected, w.id)
		return errs.Database.Of(err)
	})
	if err != nil {
		slog.Warn("document: forget a round's blocks", "document", w.id, "err", err)
		return
	}
	w.saved = false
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
// done with. With nothing worth keeping written, what was there stays.
func (w *Writer) Done() error { return w.save(StateDone, w.parser.Blocks()) }

// Stop ends it before it was whole (it failed, or the student stopped it),
// keeping what was written, unless it was to replace a whole document: that
// one is worth more than part of a new one, and is put back. Not for a step
// cut short by PSet closing or its subject removed: that one runs again, and
// stays being written until then. With nothing worth keeping written, what
// was there stays.
func (w *Writer) Stop() error { return w.save(StateStopped, w.parser.Blocks()) }

// save writes the blocks so far, unless there are older ones to keep and
// nothing yet to replace them with: then an end puts back the whole document
// there was, or settles one left being written, as stopped. One that is Done
// is done with its rounds.
func (w *Writer) save(state State, blocks []doc.Block) error {
	saved := w.saved
	err := w.write(func(tx *sql.Tx) error {
		if !saved {
			if err := w.look(tx); err != nil {
				return err
			}
		}
		if len(blocks) == 0 && state == StateStopped || w.holds() || state == StateStopped && w.before.whole() {
			if state == StateWriting {
				return nil
			}
			if w.before.whole() {
				if _, err := tx.Exec(putBack, w.before.blocks, w.before.state, w.before.corrected, w.id); err != nil {
					return errs.Database.Wrap(err)
				}
				saved = false
			}
			_, err := tx.Exec(`UPDATE documents SET state = CASE state WHEN 'writing' THEN 'stopped' ELSE state END,
				rounds = CASE ? WHEN 'done' THEN '[]' ELSE rounds END WHERE id = ?`, string(state), w.id)
			return errs.Database.Of(err)
		}
		if !saved && w.with != nil {
			if err := w.with(tx); err != nil {
				return err
			}
		}
		if !saved && w.before.whole() {
			if _, err := tx.Exec(`UPDATE documents SET previous = json_object('blocks', ?, 'corrected', ?) WHERE id = ?`,
				w.before.blocks, w.before.corrected, w.id); err != nil {
				return errs.Database.Wrap(err)
			}
		}
		saved = true
		return Save(context.WithoutCancel(w.ctx), tx, w.id, state, blocks, nil)
	})
	if err == nil {
		w.saved = saved
	}
	return err
}

// With has fn run in the same write as the first of this writer's blocks to
// be saved, for a caller that keeps something beside the document that must
// change with it (a turn's tools and book). An error undoes both, and the next
// save tries again.
func (w *Writer) With(fn func(tx *sql.Tx) error) { w.with = fn }

// Holds says whether what was there before still stands (see With).
func (w *Writer) Holds() bool { return w.holds() }

// holds says whether what was there stays for now: there are older blocks,
// and none of this writer's could be read yet.
func (w *Writer) holds() bool {
	return !w.saved && w.before.any() && !slices.ContainsFunc(w.parser.Blocks(), func(b doc.Block) bool { return doc.TypeOf(b) != doc.TypeRaw })
}

// look reads what there is to put back.
func (w *Writer) look(q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) error {
	return errs.Database.Of(q.QueryRowContext(context.WithoutCancel(w.ctx), `SELECT
			CASE previous WHEN '' THEN state ELSE 'done' END,
			CASE previous WHEN '' THEN blocks ELSE json_extract(previous, '$.blocks') END,
			CASE previous WHEN '' THEN corrected ELSE json_extract(previous, '$.corrected') END
		FROM documents WHERE id = ?`, w.id).
		Scan(&w.before.state, &w.before.blocks, &w.before.corrected))
}

// write is a store write as PSet that outlives the writer's ctx.
func (w *Writer) write(fn func(*sql.Tx) error) error {
	return w.s.store.Write(context.WithoutCancel(w.ctx), change.ActorPSet, "", fn)
}

// Set writes a whole document at once: its blocks, its state, and which
// blocks a check corrected after they could have been read. The page reads
// it again. One done forgets its rounds.
func (s *Service) Set(ctx context.Context, id string, state State, blocks []doc.Block, corrected []int) error {
	return s.store.Write(ctx, change.ActorPSet, "", func(tx *sql.Tx) error { return Save(ctx, tx, id, state, blocks, corrected) })
}

// Save is Set inside the caller's store write.
func Save(ctx context.Context, tx *sql.Tx, id string, state State, blocks []doc.Block, corrected []int) error {
	b, err := json.Marshal(append([]doc.Block{}, blocks...))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	slices.Sort(corrected)
	c, err := json.Marshal(append([]int{}, corrected...))
	if err != nil {
		return errs.Data.Wrap(err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE documents SET blocks = ?1, state = ?2, corrected = ?3,
		rounds = CASE ?2 WHEN 'done' THEN '[]' ELSE rounds END,
		previous = CASE ?2 WHEN 'done' THEN '' ELSE previous END WHERE id = ?4`, string(b), string(state), string(c), id)
	return errs.Database.Of(err)
}
