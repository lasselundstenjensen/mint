// Package reviewer holds the evals of the reviewer agent (eval-rules.md §5,
// ADR 0013). It has only tests.
//
// Each folder in testdata/cases is a PR in the project testdata/shop:
//
//	case.yaml           the issue and the PR
//	answer/answer.yaml  the right verdict, and the defects to find
//	(other files)       those that the PR adds or changes
package reviewer
