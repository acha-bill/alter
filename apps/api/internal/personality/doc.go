// Package personality runs the personality check. It is pure: the same answers
// always give the same question, result and recommendations, and nothing here
// reads the clock, the network or the database.
//
//	func New(c *catalog.Catalog) *Engine
//	func (e *Engine) Validate(answers []Answer) error
//	func (e *Engine) NextQuestion(answers []Answer) (Next, error)
//	func (e *Engine) Score(answers []Answer) (Result, error)
//	func (e *Engine) View(answers []Answer, editedSummary *string) (View, error) // API response body
//	func (e *Engine) Recommend(r Result) []Recommendation // always 3, best first
//
// # Use
//
// Send every answer so far, in the order given, with a nil Choice for a skipped
// question. NextQuestion returns the next one until Next.Done is true, after 8
// to 10 questions. To change an earlier answer, replace it in place: later
// answers stay valid.
//
// Store the answers with Result.BankVersion and call Score again when a result
// is needed. Reject a stored set whose version differs from
// catalog.BankVersion instead of rescoring it. A run may be scored early.
//
// # Scoring
//
// Each question is mainly about one dimension and may say a little about
// another. A dimension's score is the weighted average of its answers, from -1
// to 1. Confidence grows with evidence and falls when answers disagree or a
// question about that dimension is skipped. A skip never changes a score.
//
// Each archetype is defined by a leaning on two dimensions. The best supported
// pair wins, and both leanings must be backed by answers. With too few answers
// the result is "Still getting to know you". With enough answers and no
// supported pair it is "Many-sided". Result.Because lists the answers that led
// to the result and Result.ButAlso lists answers that point the other way.
package personality
