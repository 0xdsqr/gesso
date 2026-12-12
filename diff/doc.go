// Package diff compares texts line by line and reads unified diffs, giving
// the hunks, line numbers and word-level changes a diff view draws.
//
// [Compare] diffs two versions of a text with Myers' algorithm, after
// trimming their common start and end, and [Parse] reads the output of git
// diff. Both return a [File] of [Hunk] values whose lines carry their
// numbers on each side and, for changed pairs, the ranges of words that
// changed. The runs of unchanged lines between hunks are [Gap] values,
// which can be expanded when the old text is known.
//
//	f := diff.Compare(before, after, diff.DefaultContext)
//	for _, h := range f.Hunks {
//		fmt.Println(h.Header())
//	}
//
// [Edits] and [Words] expose the underlying line and word comparisons.
package diff
