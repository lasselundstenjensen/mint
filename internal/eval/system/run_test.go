package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// scripted plays all three agents. What it does follows from the issue's
// title:
//
//	title has     author           reviewer                    fixer
//	-----------   --------------   -------------------------   --------------
//	(nothing)     commits a file   approves                    -
//	"rough"       commits a file   requests changes once       commits a file
//	"endless"     commits a file   always requests changes     commits a file
//	"stubborn"    commits a file   requests changes            commits nothing
//	"hard"        commits a file   escalates                   -
//	"empty"       commits nothing  -                           -
//	"broken"      returns an error -                           -
type scripted struct {
	t     *testing.T
	calls []string // "author feat: x", ... in order
}

func (a *scripted) commit(task api.AgentTask, name string) {
	a.t.Helper()
	write(a.t, task.Dir, name, name+"\n")
	eval.Git(a.t, task.Dir, "add", ".")
	eval.Git(a.t, task.Dir, "commit", "-qm", "feat: add "+name)
}

func (a *scripted) called(agent string, task api.AgentTask) string {
	a.calls = append(a.calls, agent+" "+task.Issue.Title)
	return task.Issue.Title
}

func (a *scripted) Author(_ context.Context, task api.AgentTask) (api.Authored, error) {
	switch title := a.called("author", task); {
	case strings.Contains(title, "broken"):
		return api.Authored{}, errors.New("the model is down")
	case strings.Contains(title, "empty"):
		return api.Authored{Title: title}, nil
	}
	a.commit(task, task.Issue.ID+".txt")
	return api.Authored{Title: task.Issue.Title, Description: "Does it."}, nil
}

func (a *scripted) Review(_ context.Context, task api.AgentTask) (api.ReviewInput, error) {
	title := a.called("reviewer", task)
	switch first := task.PR.Revision == 1; {
	case strings.Contains(title, "hard"):
		return api.ReviewInput{Verdict: "escalate", Escalation: &api.EscalationInput{Trigger: "judgement", Question: "Do we want this?", Assessment: "It works."}}, nil
	case strings.Contains(title, "endless"), strings.Contains(title, "stubborn"), first && strings.Contains(title, "rough"):
		return api.ReviewInput{Verdict: "request-changes", Body: "Add a test."}, nil
	}
	return api.ReviewInput{Verdict: "approve"}, nil
}

func (a *scripted) Fix(_ context.Context, task api.AgentTask) ([]api.ThreadInput, error) {
	if title := a.called("fixer", task); !strings.Contains(title, "stubborn") {
		a.commit(task, fmt.Sprintf("%s-fix%d.txt", task.Issue.ID, task.PR.Revision))
	}
	return nil, nil
}

// runFixture sets mint up with one issue per title, all labelled factory.
// With trusting, the approvals of agents count.
func runFixture(t *testing.T, trusting bool, titles ...string) (string, *api.Service, map[string]string) {
	t.Helper()
	dir, svc := setUp(t, "Alice")
	if trusting {
		eval.Git(t, dir, "checkout", "-q", "main")
		write(t, dir, ".mint/policy.yaml", "required_approvals: 1\nagent_approvals_count: true\n")
		eval.Git(t, dir, "commit", "-qam", "chore: trust agents")
		eval.Git(t, dir, "checkout", "-q", "feat/x")
	}
	ids := map[string]string{}
	for _, title := range titles {
		is := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: title}))
		must[*api.Issue](t)(svc.SetLabel(ctx, is.ID, "factory", true, ""))
		ids[title] = is.ID
	}
	return dir, svc, ids
}

// TestRun takes issues through the factory with scripted agents (R-FAC-02).
// Each issue comes out as its script says, and none stops the next:
//
//	issue      steps                                         outcome
//	--------   -------------------------------------------   -------
//	smooth     author, review, land                          done
//	broken     author fails                                  failed
//	empty      author commits nothing                        waiting
//	hard       author, review escalates                      waiting
//	rough      author, review, fix, review, land             done
//	stubborn   author, review, fix changes nothing           waiting
//	endless    author, then review and fix until the limit   waiting
//	last       author, review, land                          done
func TestRun(t *testing.T) {
	t.Parallel()
	for _, backend := range eval.Backends(t, "E-FAC-02") {
		t.Run(backend, func(t *testing.T) {
			want := []struct{ title, steps, outcome, why string }{
				{"feat: smooth", "author reviewer", "done", ""},
				{"feat: broken", "author", "failed", "the model is down"},
				{"feat: empty", "author", "waiting", "no commits"},
				{"feat: hard", "author reviewer", "waiting", "human"},
				{"feat: rough", "author reviewer fixer reviewer", "done", ""},
				{"feat: stubborn", "author reviewer fixer", "waiting", "no commits"},
				{"feat: endless", "author reviewer fixer reviewer fixer reviewer fixer reviewer", "waiting", "after 3 fixes"},
				{"feat: last", "author reviewer", "done", ""},
			}
			var titles []string
			for _, w := range want {
				titles = append(titles, w.title)
			}
			dir, svc, ids := runFixture(t, true, titles...)
			before := eval.Git(t, dir, "status", "--porcelain", "--branch")
			agents := &scripted{t: t}
			results := must[[]api.RunResult](t)(svc.Run(ctx, nil, agents))
			if len(results) != len(want) {
				t.Fatalf("%d results, want %d: %+v", len(results), len(want), results)
			}
			for i, w := range want {
				var steps []string
				for _, c := range agents.calls {
					if agent, title, _ := strings.Cut(c, " "); title == w.title {
						steps = append(steps, agent)
					}
				}
				r := results[i]
				if r.Title != w.title || r.Outcome != w.outcome || !strings.Contains(r.Why, w.why) || strings.Join(steps, " ") != w.steps {
					t.Errorf("%s: %+v after %v, want %s after %s", w.title, r, steps, w.outcome, w.steps)
				}
				is := must[*api.Issue](t)(svc.GetIssue(ctx, ids[w.title]))
				if landed := is.State == "closed"; landed != (w.outcome == "done") || len(is.Links) > 1 {
					t.Errorf("%s: issue %s with PRs %v", w.title, is.State, is.Links)
				}
			}
			// Every change on main came through review, and the person's own
			// checkout was left alone.
			since := eval.Git(t, dir, "log", "--format=%H", "--grep=trust agents", "main")
			if v := must[*api.Verification](t)(svc.Verify(ctx, "main", since)); v.Checked != 4 || len(v.Flagged) != 0 {
				t.Errorf("main after the run: %+v", v)
			}
			if after := eval.Git(t, dir, "status", "--porcelain", "--branch"); after != before {
				t.Errorf("checkout before %q, after %q", before, after)
			}
			if n := strings.Count(eval.Git(t, dir, "worktree", "list"), "\n"); n != 0 {
				t.Errorf("%d worktrees left behind", n)
			}
		})
	}
}

// TestRunWaitsForHuman: by default an agent's approval is advisory. The
// run leaves the PR to a human; once they approve, the next run lands it.
//
//	run ──► author, review ──► waiting ──► Alice approves ──► run ──► landed
func TestRunWaitsForHuman(t *testing.T) {
	t.Parallel()
	_, svc, _ := runFixture(t, false, "feat: smooth")
	agents := &scripted{t: t}
	first := must[[]api.RunResult](t)(svc.Run(ctx, nil, agents))
	if len(first) != 1 || first[0].Outcome != "waiting" || first[0].PR == "" {
		t.Fatalf("first run: %+v", first)
	}
	must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: first[0].PR, Verdict: "approve"}))
	second := must[[]api.RunResult](t)(svc.Run(ctx, nil, agents))
	if len(second) != 1 || second[0].Outcome != "done" || len(agents.calls) != 2 {
		t.Fatalf("second run: %+v after %v", second, agents.calls)
	}
	if pr := must[*api.PR](t)(svc.GetPR(ctx, first[0].PR)); pr.State != "merged" {
		t.Errorf("PR is %s, want merged", pr.State)
	}
}

// TestRunSelection: a run works on exactly the selected issues, and on
// none when one of them cannot be selected (R-FAC-01).
func TestRunSelection(t *testing.T) {
	t.Parallel()
	eval.Backends(t, "E-FAC-01")
	_, svc, ids := runFixture(t, true, "feat: one", "feat: two")
	agents := &scripted{t: t}
	if _, err := svc.Run(ctx, []string{ids["feat: one"], "NOPE"}, agents); !errors.Is(err, api.ErrNotFound) || len(agents.calls) != 0 {
		t.Errorf("unknown issue: %v after %v, want refused before any work", err, agents.calls)
	}
	plain := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "feat: plain"}))
	must[[]api.RunResult](t)(svc.Run(ctx, []string{plain.ID}, agents))
	must[[]api.RunResult](t)(svc.Run(ctx, nil, agents))
	if got := strings.Join(agents.calls, ", "); got != "author feat: plain, reviewer feat: plain, author feat: one, reviewer feat: one, author feat: two, reviewer feat: two" {
		t.Errorf("worked on: %s", got)
	}
}
