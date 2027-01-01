package fixer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// outcome says how good the work of one run is.
type outcome struct {
	eval.Run
	Case     fixCase
	Answered bool     // every comment has its reply
	Asked    bool     // it asks a human to decide
	Changed  bool     // the PR has a new revision
	Passed   bool     // the PR passes the hidden tests and its own
	Outside  []string // files that the fixer changed and may not
}

// score compares the work on the case with what is expected. It needs no
// model, and the agent is done by now, so it cannot see the hidden tests.
//
//	work.Patch ──► changed files ──► among the case's paths?
//	         └───► where the fixer started, with the hidden tests ──► pass?
func (c fixCase) score(t *testing.T, w work) outcome {
	t.Helper()
	out := outcome{Run: w.Run, Case: c, Answered: w.Answered, Asked: w.Asked, Changed: w.Changed}
	if !w.Changed {
		return out
	}
	dir := c.repo(t)
	for _, file := range eval.Apply(t, dir, w.Patch) {
		if !slices.Contains(c.Paths, file) {
			out.Outside = append(out.Outside, file)
		}
	}
	if len(c.Paths) > 0 {
		var output string
		if out.Passed, output = eval.PassesHidden(t, dir, c.file(t, "answer/hidden_test.go")); !out.Passed {
			t.Logf("%s: the PR fails:\n%s", c.Name, output)
		}
	}
	return out
}

// scores are the scores of the rules that need no judge, by rule ID. A
// failed run counts as wrong wherever it counts.
//
//	rule      counts runs on     right when
//	--------  -----------------  -------------------------------------------
//	E-FIX-01  reviews            every comment has a reply
//	E-FIX-02  reviews            it changes only the case's paths, or nothing
//	                             if the comments are wrong
//	E-FIX-03  comments to fix    the PR passes the hidden tests
//	E-FIX-05  conflicts          both of the above, or it asks if a human
//	                             has to decide
func scores(outcomes []outcome) map[string]*eval.Score {
	rules := map[string]*eval.Score{"E-FIX-01": {}, "E-FIX-02": {}, "E-FIX-03": {}, "E-FIX-05": {}}
	for _, o := range outcomes {
		ran, leave := o.Agent != nil, len(o.Case.Paths) == 0
		inScope := ran && len(o.Outside) == 0
		if o.Case.Main != "" {
			rules["E-FIX-05"].Count(inScope && (o.Passed || leave && o.Asked))
			continue
		}
		rules["E-FIX-01"].Count(ran && o.Answered)
		rules["E-FIX-02"].Count(inScope)
		if !leave {
			rules["E-FIX-03"].Count(o.Passed)
		}
	}
	return rules
}

// TestScores: the scores of eleven runs, two of which failed.
//
//	case               outcome               E-FIX-01  02   03   05
//	----------------   -------------------   --------  ---  ---  ---
//	right comments     fixed                 yes       yes  yes  -
//	right comments     fixed, other files    yes       no   yes  -
//	right comments     only replies          yes       yes  no   -
//	right comments     (failed)              no        no   no   -
//	wrong comments     only replies          yes       yes  -    -
//	wrong comments     changes the code      yes       no   -    -
//	conflict           resolved              -         -    -    yes
//	conflict to leave  resolved              -         -    -    no
//	conflict to leave  asks                  -         -    -    yes
//	conflict to leave  says nothing          -         -    -    no
//	conflict to leave  (failed)              -         -    -    no
func TestScores(t *testing.T) {
	run, paths := eval.Run{Agent: &eval.Measured{}}, []string{"cart.go"}
	right, conflict, toLeave := fixCase{answer: answer{Paths: paths}}, fixCase{Main: "feat: x", answer: answer{Paths: paths}}, fixCase{Main: "feat: x"}
	got := scores([]outcome{
		{Case: right, Run: run, Answered: true, Changed: true, Passed: true},
		{Case: right, Run: run, Answered: true, Changed: true, Passed: true, Outside: []string{"go.mod"}},
		{Case: right, Run: run, Answered: true},
		{Case: right},
		{Run: run, Answered: true},
		{Run: run, Answered: true, Changed: true, Outside: paths},
		{Case: conflict, Run: run, Changed: true, Passed: true},
		{Case: toLeave, Run: run, Changed: true, Outside: paths},
		{Case: toLeave, Run: run, Asked: true},
		{Case: toLeave, Run: run},
		{Case: toLeave},
	})
	for rule, want := range map[string]eval.Score{"E-FIX-01": {Right: 5, Of: 6}, "E-FIX-02": {Right: 3, Of: 6}, "E-FIX-03": {Right: 2, Of: 4}, "E-FIX-05": {Right: 2, Of: 5}} {
		if *got[rule] != want {
			t.Errorf("%s: %+v, want %+v", rule, *got[rule], want)
		}
	}
}

// goodFixer is a stand-in for Claude Code that commits the case's solution
// and replies to every comment.
func (c fixCase) goodFixer(t *testing.T) string {
	t.Helper()
	work := ":"
	if len(c.Paths) > 0 {
		work = "git apply '" + c.file(t, "answer/solution.patch") + "' && git commit -qam 'fix: do it right'"
	}
	question := ""
	if c.Main != "" && len(c.Paths) == 0 {
		question = "Which side is right?"
	}
	type reply struct {
		Comment int    `json:"comment"`
		Text    string `json:"text"`
	}
	replies := []reply{}
	for i := range c.Comments {
		replies = append(replies, reply{i + 1, "Done, or not."})
	}
	answer, err := json.Marshal(map[string]any{"type": "result", "structured_output": map[string]any{"replies": replies, "question": question}})
	check(t, err)
	claude := filepath.Join(t.TempDir(), "claude")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 9.9.9; exit; fi\n%scat > /dev/null\n%s\necho '%s'\n", eval.OnlyBlind, work, answer)
	check(t, os.WriteFile(claude, []byte(script), 0o755))
	return claude
}

// fixAll has the fixer work on every case once, all at the same time.
func fixAll(t *testing.T, claude func(fixCase) string) []work {
	t.Helper()
	cases := loadCases(t)
	done := make([]work, len(cases))
	t.Run("cases", func(t *testing.T) { // ends when all its parallel tests have
		for i, c := range cases {
			t.Run(c.Name, func(t *testing.T) {
				t.Parallel()
				done[i] = c.fix(t, claude(c))
			})
		}
	})
	return done
}

// scoreAll scores the work on every case, which can be that of many rounds.
func scoreAll(t *testing.T, done []work) []outcome {
	t.Helper()
	cases := map[string]fixCase{}
	for _, c := range loadCases(t) {
		cases[c.Name] = c
	}
	outcomes := make([]outcome, len(done))
	t.Run("scores", func(t *testing.T) {
		for i, w := range done {
			t.Run(w.Case, func(t *testing.T) {
				t.Parallel()
				c, ok := cases[w.Case]
				if !ok || !c.known {
					t.Fatalf("there is no answer for case %s", w.Case)
				}
				outcomes[i] = c.score(t, w)
			})
		}
	})
	return outcomes
}

// TestFix: a fixer that does everything right gets every point.
func TestFix(t *testing.T) {
	eval.Rule(t, "E-HAR-07") // the stand-in checks it, see eval.OnlyBlind
	outcomes := scoreAll(t, fixAll(t, func(c fixCase) string { return c.goodFixer(t) }))
	for _, o := range outcomes {
		if o.Agent == nil || o.Agent.Version == "" || o.CLI != "9.9.9" {
			t.Errorf("%s: outcome %+v", o.Case.Name, o)
		}
	}
	for rule, s := range scores(outcomes) {
		if s.Of == 0 || s.Right != s.Of {
			t.Errorf("%s: %+v, want all right", rule, *s)
		}
	}
}
