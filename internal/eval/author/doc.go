// Package author holds the evals of the author agent (eval-rules.md §4,
// ADR 0013). It has only tests.
//
// Each folder in testdata/tasks is an issue in the project
// ../reviewer/testdata/shop:
//
//	task.yaml       the issue, and what a good author does with it
//	hidden_test.go  tests that its PR has to pass and that it never sees
//	solution.patch  one right solution, to prove that the task can be solved
//
// A task that a human must decide something for first has only task.yaml.
package author
