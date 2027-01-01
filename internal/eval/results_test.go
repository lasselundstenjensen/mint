package eval

import (
	"strings"
	"testing"
)

// TestGate: a changed agent lands only with results of its own that are not
// below the baseline.
//
//	results                         problems
//	-----------------------------   ------------------
//	at the baseline of 0.8          none
//	0.76, within the tolerance      none
//	0.72                            below the baseline
//	of another agent                agent has changed
//	of other cases                  cases have changed
//	without the rule                no score
func TestGate(t *testing.T) {
	t.Parallel()
	Rule(t, "E-HAR-05")
	now := Measured{Version: "2", Model: "some-model", Config: "abc"}
	with := func(right int) Results {
		return Results{Agent: now, Cases: "cases", Scores: map[string]*Score{"E-REVA-03": {right, 25}}}
	}
	other, moved, empty := with(20), with(20), with(20)
	other.Agent.Config = "before"
	moved.Cases = "before"
	empty.Scores = nil
	for name, c := range map[string]struct {
		results Results
		want    string // empty for no problem
	}{
		"at the baseline":      {with(20), ""},
		"within the tolerance": {with(19), ""},
		"too low":              {with(18), "E-REVA-03: 18 of 25 is below the baseline of 0.8"},
		"another agent":        {other, "the agent has changed"},
		"other cases":          {moved, "the cases have changed"},
		"no score":             {empty, "E-REVA-03 has no score"},
	} {
		got := c.results.Problems(now, "cases", map[string]float64{"E-REVA-03": 0.8})
		if c.want == "" && len(got) > 0 || c.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], c.want)) {
			t.Errorf("%s: problems %q, want %q", name, got, c.want)
		}
	}
}
