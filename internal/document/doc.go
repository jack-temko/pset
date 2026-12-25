// Package document keeps the documents PSet writes: a question's guide or an
// Ask turn's answer, one kind of thing with one stream
// (ideas/backend-courses-grill.md, D5). Its blocks are internal/doc's, whose
// parser checks and repairs them; here they are saved as each is finished
// and sent to the page as they are written.
package document
