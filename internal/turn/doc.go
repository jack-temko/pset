// Package turn is Ask on the new backend (track 6 of
// ideas/backend-courses.md): one running conversation per course
// (ideas/ask-pane-grill.md, K1). A question is a turn; its one step,
// answer, runs the old tutor's loop and prompt (internal/ask,
// internal/agent) over the course's materials and writes a document.
package turn
