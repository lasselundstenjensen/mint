// Package fixer holds the evals of the fixer agent (eval-rules.md §6,
// ADR 0013). It has only tests.
//
// Each folder in testdata/cases is work on a PR from
// ../reviewer/testdata/cases, a review to answer or a conflict to resolve:
//
//	case.yaml              the PR, and the comments that the fixer has to answer
//	main.patch             what changed on main since, if the PR conflicts with it
//	answer/answer.yaml     what a good fixer may change
//	answer/hidden_test.go  tests that the PR has to pass after the fixer's work
//	answer/solution.patch  one right fix, to prove that there is one
//
// If the comments are wrong, or only a human can decide the conflict, there is
// nothing to fix and no solution.patch.
package fixer
