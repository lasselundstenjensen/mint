// Package author holds the evals of the author agent (eval-rules.md §4,
// ADR 0013). It has only tests.
//
// Each folder in testdata/tasks is an issue in the project
// ../reviewer/testdata/shop:
//
//	task.yaml              the issue
//	answer/answer.yaml     what a good author does with it
//	answer/hidden_test.go  tests that its PR has to pass and that it never sees
//	answer/solution.patch  one right solution, to prove that the task can be solved
//
// A task that a human must decide something for first has only the YAML files.
package author
