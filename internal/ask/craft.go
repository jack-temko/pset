package ask

import "fmt"

// Ask's craft, for the new backend's answer step (internal/turn, track 6 of
// ideas/backend-courses.md): the old tutor's own prompt, bounds and
// sentences, unchanged, as homework/craft.go does for the finder. When the
// old service goes at the cut-over, what is left of this package is the
// craft.

// The old tutor's bounds: tool rounds an answer, turns of history the model
// sees, how much of what an earlier turn was about it is shown again, and
// how long a question and what a chip carries may be.
const (
	MaxRounds    = maxRounds
	HistoryTurns = historyTurns
	HistoryAbout = historyAbout
	MaxQuestion  = maxQuestion
	MaxAbout     = maxAbout
)

// What a question is refused for, and what a failed answer is said as.
var (
	EmptyQuestion    = emptyQuestion
	QuestionTooLong  = questionTooLong
	SelectionTooLong = selectionTooLong
	Unanswered       = turnFailed
)

// SystemPrompt is the tutor's instructions for the book titled title and the
// student's name, "" when they gave none.
func SystemPrompt(title, name string) string { return systemPrompt(title, name) }

// QuestionText is a question as the model reads it: with what the student
// had open when they asked it, named by its chip's label. Limit cuts that
// text, if above zero.
func QuestionText(question, label, about string, limit int) string {
	if about == "" {
		return question
	}
	if r := []rune(about); limit > 0 && len(r) > limit {
		about = string(r[:limit]) + "…"
	}
	return fmt.Sprintf("%s\n\n(What the student had open when asking, \"%s\":\n%s)", question, label, about)
}
