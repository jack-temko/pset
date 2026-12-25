package remember

// Source is who saved a memory.
type Source string

const (
	// SourceYou is the student, typing it in the memory list.
	SourceYou Source = "you"
	// SourceAsk is Ask, told to remember it in a question.
	SourceAsk Source = "ask"
)

// Memory is one preference about how the student wants answers in a course,
// a sentence or two. PSet follows every one, in Ask and in guides.
type Memory struct {
	// ID is the memory's id.
	ID string `json:"id"`
	// Seq is the change-log sequence of its last change.
	Seq int64 `json:"seq"`
	// CourseID is the course it is for.
	CourseID string `json:"courseId"`
	// Text is what is remembered; it may hold line breaks.
	Text string `json:"text"`
	// Source is who saved it.
	Source Source `json:"source"`
	// Kept is false while Ask saved it and the student has not kept or
	// edited it yet: the list's New side. It is followed either way.
	Kept bool `json:"kept"`
	// TurnID is the question Ask saved it in, to open that chat; absent for
	// the student's own, and once that question is cleared.
	TurnID string `json:"turnId,omitempty"`
	// CreatedAt is when it was saved (RFC 3339).
	CreatedAt string `json:"createdAt"`
	// RemovedAt is when the student removed it (RFC 3339): hidden, and back
	// with Undo for a week. Absent while it is there.
	RemovedAt string `json:"removedAt,omitempty"`
}

// Memories is GET /api/courses/{id}/memories: a course's, newest first.
type Memories struct {
	// Memories is every memory not removed. Never null.
	Memories []Memory `json:"memories"`
}

// The memory actions' inputs (internal/action).
type (
	// Add is a memory the student types.
	Add struct {
		CourseID string `json:"courseId"`
		Text     string `json:"text"`
	}
	// Edit changes what a memory says. Editing one Ask saved keeps it.
	Edit struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	// Keep takes a memory Ask saved off the list's New side.
	Keep struct {
		ID string `json:"id"`
	}
	// Remove forgets a memory: hidden, and back with Undo for a week.
	Remove struct {
		ID string `json:"id"`
	}
	// Save is a memory Ask saves when the student tells it to: the server's
	// own, never the page's. Replaces is the memory it corrects, if any.
	Save struct {
		CourseID string `json:"courseId"`
		TurnID   string `json:"turnId,omitempty"`
		Text     string `json:"text"`
		Replaces string `json:"replaces,omitempty"`
	}
)
