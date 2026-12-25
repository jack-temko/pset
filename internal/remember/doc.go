// Package remember is how the student wants answers in a course: units,
// notation, how much working to show, a sentence each. It is the memory of
// the new backend, on the store and the action catalog, beside the old
// internal/memory, which holds the same per book for the old screens and
// goes with them at the cut-over (track 9). It knows nothing of the model:
// Ask and the guide read it through a Notebook, the shape their loop wants.
// Spec: design/memory.md and design/backend.md, "Memory".
package remember
