// Package fixer holds the evals of the fixer agent (eval-rules.md §6,
// ADR 0013). It has only tests.
//
// Each folder in testdata/cases is a review of a PR from
// ../reviewer/testdata/cases:
//
//	case.yaml       the PR, and the comments that the fixer has to answer
//	hidden_test.go  tests that the PR has to pass after the fixer's work
//	solution.patch  one right fix, to prove that there is one
//
// If the comments are wrong, there is nothing to fix and no solution.patch.
package fixer
