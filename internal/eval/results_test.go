package eval

import (
	"reflect"
	"strings"
	"testing"
)

// TestGate: a changed agent lands only with work of its own that scores not
// below the baseline, and with the scores that follow from that work.
//
//	work                            problem
//	-----------------------------   ---------------------------
//	20 of 25, baseline 0.8          none
//	19 of 25, within the tolerance  none
//	18 of 25                        below the baseline
//	by another agent                agent has changed
//	on other inputs                 given has changed
//	with a run left out             run 24 times
//	other scores written            does not follow
func TestGate(t *testing.T) {
	t.Parallel()
	Rule(t, "E-HAR-05", "E-HAR-08")
	now := Measured{Version: "2", Model: "some-model", Config: "abc"}
	type work struct {
		Run
		Right bool
	}
	score := func(runs []work) Results {
		r := Results{Scores: map[string]*Score{"E-REVA-03": {}}}
		for _, w := range runs {
			r.Add("clean", "approve", w.Run)
			r.Scores["E-REVA-03"].Count(w.Right)
		}
		return r
	}
	for name, c := range map[string]struct {
		right, runs    int
		inputs, config string
		written        int    // how many are right according to results.json
		want           string // empty for no problem
	}{
		"at the baseline":      {20, 25, "now", "abc", 20, ""},
		"within the tolerance": {19, 25, "now", "abc", 19, ""},
		"too low":              {18, 25, "now", "abc", 18, "E-REVA-03: 18 of 25 is below the baseline of 0.8"},
		"another agent":        {20, 25, "now", "before", 20, "the agent has changed"},
		"other inputs":         {20, 25, "before", "abc", 20, "what the agent is given in its evals has changed"},
		"a run left out":       {20, 24, "now", "abc", 20, "clean was run 24 times, want 25"},
		"edited scores":        {20, 25, "now", "abc", 25, "results.json does not follow from work.json"},
	} {
		dir := t.TempDir()
		runs := func(right int) []work {
			var all []work
			for i := range c.runs {
				all = append(all, work{Run{Agent: &Measured{Version: "2", Model: "some-model", Config: c.config}, CLI: "9.9.9"}, i < right})
			}
			return all
		}
		SaveWork(t, dir, c.inputs, runs(c.right))
		WriteJSON(t, dir+"/results.json", score(runs(c.written)))
		WriteJSON(t, dir+"/baseline.json", map[string]float64{"E-REVA-03": 0.8})
		got := problems(t, dir, now, "now", []string{"clean"}, 25, score)
		if c.want == "" && len(got) > 0 || c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want)) {
			t.Errorf("%s: problems %q, want %q", name, got, c.want)
		}
	}
	if got := (Results{}).lowScores(map[string]float64{"E-REVA-03": 0.8}); len(got) != 1 || got[0] != "E-REVA-03 has no score" {
		t.Errorf("without the rule: problems %q", got)
	}
}

// TestTiers: two runs on easy cases, both right, and two on hard ones.
//
//	case   right   counts for
//	----   -----   -------------------
//	easy   yes     E-AUT-01
//	easy   yes     E-AUT-01
//	hard   yes     E-AUT-01 hard
//	hard   no      E-AUT-01 hard
func TestTiers(t *testing.T) {
	type run struct{ hard, right bool }
	got := Tiers([]run{{false, true}, {true, true}, {false, true}, {true, false}}, func(r run) bool { return r.hard },
		func(runs []run) map[string]*Score {
			rules := map[string]*Score{"E-AUT-01": {}, "E-AUT-02": {}} // nothing counts for 02
			for _, r := range runs {
				rules["E-AUT-01"].Count(r.right)
			}
			return rules
		})
	want := map[string]*Score{"E-AUT-01": {2, 2}, "E-AUT-02": {}, "E-AUT-01 hard": {1, 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("scores %v, want %v", got, want)
	}
}
