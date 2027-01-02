package system

import (
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestLandedByAgents: each landed commit names the agent that wrote it, with
// its version, and the PR in the commit leads to the rest (R-MRG-02,
// R-AGT-03).
//
//	author commits ──► Alice asks for a change ──► fixer commits ──► Alice approves
//
//	landed by        on main
//	--------------   --------------------------------------------------
//	rebase           two commits: Mint-Agent author@1, then fixer@2
//	squash-rebase    one commit:  Mint-Agent author@1, the PR's author
func TestLandedByAgents(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-AGT-02")
	eval.Rule(t, "E-MRG-02")
	for strategy, want := range map[string]string{"rebase": "author fixer", "squash-rebase": "author"} {
		t.Run(strategy, func(t *testing.T) {
			t.Parallel()
			dir, svc, ids := runFixture(t, false, "Discounts")
			eval.Git(t, dir, "checkout", "-q", "main")
			base := eval.Git(t, dir, "rev-parse", "main")
			run := func(work, answer string) api.RunResult {
				claude, _ := writerStandIn(t, work, answer)
				return must[[]api.RunResult](t)(svc.Run(ctx, []string{ids["Discounts"]}, svc.ClaudeCode(claude)))[0]
			}
			pr := run(`echo "5 %" > discount.txt && git add . && git commit -qm "feat(shop): add discounts"`,
				`{"title":"feat(shop): add discounts","what":"Adds them.","why":"Asked.","tested":"By hand.","question":"","adr":""}`).PR
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr, Verdict: "request-changes",
				Comments: []api.CommentInput{{Path: "discount.txt", StartLine: 1, Body: "Make it 6 %."}}}))
			run(`echo "6 %" > discount.txt && git commit -qam "fix(shop): give 6 %"`, `{"replies":[{"comment":1,"text":"Done."}],"question":""}`)
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr, Verdict: "approve"}))
			landed := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr, Squash: strategy == "squash-rebase"}))

			got := strings.Fields(eval.Git(t, dir, "log", "--reverse", "--format=%(trailers:key=Mint-Agent,valueonly)", base+"..main"))
			version := map[string]string{}
			for _, e := range landed.Timeline {
				if e.Run != nil {
					version[e.Actor.Name] = e.Run.Version
				}
			}
			want := strings.Fields(want)
			for i, name := range want {
				want[i] = name + "@" + version[name]
			}
			if !slices.Equal(got, want) {
				t.Errorf("the landed commits name %q, want %q", got, want)
			}
		})
	}
}
