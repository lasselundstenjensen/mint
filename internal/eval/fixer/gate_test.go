package fixer

import (
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestResults is the gate for changes to the fixer agent, its cases and their
// scoring. It calls no model: see eval.Gate.
func TestResults(t *testing.T) {
	eval.Rule(t, "E-HAR-08")
	// A run with a stand-in tells which agent mint would start.
	c := loadCases(t)[0]
	run := c.fix(t, c.goodFixer(t)).Agent
	var names []string
	for _, c := range loadCases(t) {
		names = append(names, c.Name)
	}
	eval.Gate(t, folder, *run, inputs(t), names, runsPerCase, func(done []work) eval.Results { return newResults(scoreAll(t, done)) })
}
