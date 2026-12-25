// Package backend assembles the new backend's features on the store, each
// declaring its actions in the one catalog: main serves it, the catalog's
// test walks it, and tools/actioncatalog generates it to TypeScript.
package backend

import (
	"context"
	"net/http"

	"github.com/jackt/pset/internal/action"
	"github.com/jackt/pset/internal/course"
	"github.com/jackt/pset/internal/document"
	"github.com/jackt/pset/internal/health"
	"github.com/jackt/pset/internal/incident"
	"github.com/jackt/pset/internal/library"
	"github.com/jackt/pset/internal/material"
	"github.com/jackt/pset/internal/place"
	"github.com/jackt/pset/internal/remember"
	"github.com/jackt/pset/internal/runner"
	"github.com/jackt/pset/internal/spend"
	"github.com/jackt/pset/internal/store"
	"github.com/jackt/pset/internal/study"
	"github.com/jackt/pset/internal/turn"
	"github.com/jackt/pset/internal/work"
)

// Options are what the features need beyond the store.
type Options struct {
	// Runner runs the background work; nil to declare the catalog alone.
	Runner  *runner.Runner
	DataDir string
	// Tools read PDFs; empty is the live ones.
	Tools library.Tools
	// ChatModel is the model a material's naming and contents ask, and the
	// one Ask answers with.
	ChatModel string
	// Name is the student's name, for Ask to use; nil for none.
	Name func(ctx context.Context) string
	// Embed makes search's vectors in EmbedModel's space; nil for words
	// alone.
	Embed      func(ctx context.Context, texts []string) ([][]float32, error)
	EmbedModel string
	// Ollama is what health checks the search model on; nil checks none.
	Ollama health.Ollama
	// LookPath finds a program, for health; exec.LookPath when nil.
	LookPath func(string) (string, error)
}

// Backend is the features and their catalog.
type Backend struct {
	store     *store.Store
	Actions   *action.Catalog
	Courses   *course.Service
	Materials *material.Service
	Incidents *incident.Service
	Places    *place.Service
	Health    *health.Service
	Study     *study.Service
	Spend     *spend.Service
	Documents *document.Service
	Work      *work.Service
	Memories  *remember.Service
	Ask       *turn.Service
}

// New builds every feature on s. With a nil store and no runner it is the
// catalog alone, for generating it: nothing runs.
func New(s *store.Store, o Options) *Backend {
	c := action.New(s)
	hc := health.Config{Store: s, Actions: c, DataDir: o.DataDir, Ollama: o.Ollama, LookPath: o.LookPath}
	if o.Runner != nil {
		// A nil runner in the interface would not be nil.
		hc.Conditions = o.Runner
		// What the student changes, the runner looks at again: a set's
		// ranking when its problems change.
		c.OnTouched(o.Runner.Touched)
	}
	b := &Backend{
		store:   s,
		Actions: c,
		Courses: course.New(s, c),
		Materials: material.New(material.Config{
			Store: s, Actions: c, Runner: o.Runner, DataDir: o.DataDir, Tools: o.Tools,
			ChatModel: o.ChatModel, Embed: o.Embed, EmbedModel: o.EmbedModel,
		}),
		Incidents: incident.New(s, c, o.Runner),
		Places:    place.New(s),
		Health:    health.New(hc),
		Study:     study.New(s, c),
		Spend:     spend.New(s),
		Memories:  remember.New(s, c),
		Documents: document.New(s),
	}
	b.Work = work.New(work.Config{Store: s, Actions: c, Runner: o.Runner, Materials: b.Materials, ChatModel: o.ChatModel, Seconds: b.Study.QuestionSeconds, Documents: b.Documents, Preferences: b.Memories.Preferences})
	b.Ask = turn.New(turn.Config{
		Store: s, Actions: c, Runner: o.Runner, Materials: b.Materials, Documents: b.Documents, Memories: b.Memories,
		ChatModel: o.ChatModel, Name: o.Name,
	})
	return b
}

// Routes mounts the catalog's routes, every feature's reads, and the store's
// change stream. The stream is GET /api/changes until the cut-over (track 9),
// while the old screens keep GET /api/events; then it takes /api/events over.
func (b *Backend) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/changes", b.store.Handler)
	b.Actions.Routes(mux)
	b.Courses.Routes(mux)
	b.Materials.Routes(mux)
	b.Incidents.Routes(mux)
	b.Places.Routes(mux)
	b.Health.Routes(mux)
	b.Study.Routes(mux)
	b.Spend.Routes(mux)
	b.Memories.Routes(mux)
	b.Documents.Routes(mux)
	b.Ask.Routes(mux)
	b.Work.Routes(mux)
}
