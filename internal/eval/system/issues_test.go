package system

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// setUp makes a repository with mint set up and a feature branch with one
// commit, and returns a service on it.
func setUp(t *testing.T, name string) (string, *api.Service) {
	t.Helper()
	dir := eval.Repo(t, name)
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, svc
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// TestIssueTimelineAndLinks drives issues through the API: every change
// is an append-only timeline event (E-ISS-02), records match the schema
// (E-REC-01), links show on both sides, and status counts follow
// (E-CLI-05).
func TestIssueTimelineAndLinks(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-ISS-02", "E-REC-01", "E-CLI-05") {
		t.Run(backend, func(t *testing.T) {
			dir, svc := setUp(t, "Alice")
			is := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "feat: greet", Body: "Say hello."}))
			other := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: typo"}))
			done := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "chore: tidy"}))
			must[*api.Issue](t)(svc.SetIssueState(ctx, done.ID, "closed", ""))

			ref := "refs/mint/issue/" + is.ID
			tips := []string{eval.Git(t, dir, "rev-parse", ref)}
			must[*api.Issue](t)(svc.SetLabel(ctx, is.ID, "factory", true, "orchestrator"))
			must[*api.Issue](t)(svc.SetAssignee(ctx, is.ID, "bob@example.com", true, ""))
			must[*api.Issue](t)(svc.CommentIssue(ctx, is.ID, "Hello who?", ""))
			must[*api.Issue](t)(svc.EditIssue(ctx, is.ID, "feat: greet the world", "Say hello to the world.", ""))
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: greet the world"}))
			got := must[*api.Issue](t)(svc.LinkIssue(ctx, is.ID, pr.ID[len(pr.ID)-8:], ""))
			tips = append(tips, eval.Git(t, dir, "rev-parse", ref))

			// Append-only: the ref only moved forward.
			eval.Git(t, dir, "merge-base", "--is-ancestor", tips[0], tips[1])
			var types []string
			for _, e := range got.Timeline {
				types = append(types, e.Type)
			}
			want := "issue.opened issue.labelled issue.assigned issue.commented issue.edited issue.linked"
			if strings.Join(types, " ") != want {
				t.Fatalf("timeline %v, want %s", types, want)
			}
			if got.Timeline[1].Actor.Kind != "agent" || got.Title != "feat: greet the world" {
				t.Fatalf("issue: %+v", got)
			}
			if p := must[*api.PR](t)(svc.GetPR(ctx, pr.ID)); len(p.Issues) != 1 || p.Issues[0] != is.ID {
				t.Fatalf("PR does not show the linked issue: %v", p.Issues)
			}
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", ref+":"+n)))
			}

			st := must[*api.Status](t)(svc.Status(ctx))
			if st.Issues != (api.IssueCounts{Open: 1, InProgress: 1, Done: 1}) {
				t.Fatalf("issue counts %+v", st.Issues)
			}
			if st.PRs != (api.PRCounts{Open: 1, AwaitingHumanReview: 1}) {
				t.Fatalf("PR counts %+v", st.PRs)
			}
			// An agent approval does not count as human review.
			eval.Identity(t, dir, "Bob")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: "reviewer"}))
			if st := must[*api.Status](t)(svc.Status(ctx)); st.PRs.AwaitingHumanReview != 1 {
				t.Fatalf("agent approval counted as human review: %+v", st.PRs)
			}
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			if st := must[*api.Status](t)(svc.Status(ctx)); st.PRs.AwaitingHumanReview != 0 {
				t.Fatalf("human approval not counted: %+v", st.PRs)
			}

			open := must[[]api.IssueSummary](t)(svc.ListIssues(ctx, api.IssueFilter{State: "open"}))
			labelled := must[[]api.IssueSummary](t)(svc.ListIssues(ctx, api.IssueFilter{Label: "factory"}))
			if len(open) != 2 || len(labelled) != 1 || labelled[0].ID != is.ID || open[1].ID != other.ID {
				t.Fatalf("filters: open %d, labelled %d", len(open), len(labelled))
			}
		})
	}
}

// TestLabelsFile checks R-ISS-05 and R-ISS-06 through the API.
func TestLabelsFile(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-ISS-03") {
		t.Run(backend, func(t *testing.T) {
			dir, svc := setUp(t, "Alice")
			is := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: crash"}))
			if _, err := svc.SetLabel(ctx, is.ID, "bug", true, ""); !errors.Is(err, api.ErrRule) {
				t.Fatalf("label not in labels.yaml: %v", err)
			}
			labels := filepath.Join(dir, ".mint", "labels.yaml")
			os.WriteFile(labels, []byte("labels:\n  - name: factory\n  - name: bug\n    description: Something is broken.\n"), 0o644)
			svc = must[*api.Service](t)(api.Open(ctx, dir))
			if got := must[*api.Issue](t)(svc.SetLabel(ctx, is.ID, "bug", true, "")); got.Labels[0] != "bug" {
				t.Fatalf("labels %v", got.Labels)
			}
			if opts := svc.LabelOptions(); len(opts) != 2 || !opts[0].BuiltIn || opts[1].BuiltIn {
				t.Fatalf("options %+v", opts)
			}
			os.WriteFile(labels, []byte("labels:\n  - name: bug\n"), 0o644)
			if _, err := api.Open(ctx, dir); !errors.Is(err, api.ErrConfig) || !strings.Contains(err.Error(), `"factory" is missing`) {
				t.Fatalf("labels.yaml without factory: %v", err)
			}
		})
	}
}

// TestOtherRepositoriesRejected checks R-CORE-07 through the API.
func TestOtherRepositoriesRejected(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-CORE-06") {
		t.Run(backend, func(t *testing.T) {
			_, svc := setUp(t, "Alice")
			if _, err := svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: see acme/other#3"}); !errors.Is(err, api.ErrRule) {
				t.Errorf("issue title: %v", err)
			}
			is := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: crash"}))
			if _, err := svc.CommentIssue(ctx, is.ID, "dup of https://github.com/acme/other/issues/9", ""); !errors.Is(err, api.ErrRule) {
				t.Errorf("comment: %v", err)
			}
			if _, err := svc.LinkIssue(ctx, is.ID, "acme/other#5", ""); !errors.Is(err, api.ErrRule) {
				t.Errorf("link: %v", err)
			}
			if _, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "fix: crash", Description: "Closes acme/other#1"}); !errors.Is(err, api.ErrRule) {
				t.Errorf("PR description: %v", err)
			}
		})
	}
}

// TestNoIDCollisionsAcrossClones opens 1 000 PRs and 1 000 issues in 10
// offline clones, then syncs them through one remote (E-CORE-07).
func TestNoIDCollisionsAcrossClones(t *testing.T) {
	eval.Rule(t, "E-CORE-07")
	const clones, each = 10, 100
	remote := t.TempDir()
	eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	seed := eval.Repo(t, "Seed")
	eval.Git(t, seed, "remote", "add", "origin", remote)
	if _, err := api.Init(ctx, seed); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, seed, "push", "-q", "origin", "main")

	dirs := make([]string, clones)
	for i := range dirs {
		c := newClone(t, remote, fmt.Sprintf("Dev%d", i))
		c.git("checkout", "-q", "-b", fmt.Sprintf("feat/%d", i))
		c.git("commit", "-q", "--allow-empty", "-m", "feat: work")
		dirs[i] = c.dir
	}
	var wg sync.WaitGroup
	errs := make(chan error, clones)
	for _, dir := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc, err := api.Open(ctx, dir)
			for n := 0; err == nil && n < each; n++ {
				_, err = svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: work"})
			}
			for n := 0; err == nil && n < each; n++ {
				_, err = svc.AddIssue(ctx, api.AddIssueInput{Title: "feat: idea"})
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range dirs { // a collision would make a push fail
		eval.Git(t, dir, "push", "-q", "origin", "refs/mint/*:refs/mint/*")
	}
	sync := newClone(t, remote, "Reader")
	svc := must[*api.Service](t)(api.Open(ctx, sync.dir))
	prs := must[[]api.PRSummary](t)(svc.ListPRs(ctx, ""))
	issues := must[[]api.IssueSummary](t)(svc.ListIssues(ctx, api.IssueFilter{}))
	if len(prs) != clones*each || len(issues) != clones*each {
		t.Fatalf("after sync: %d PRs and %d issues, want %d each", len(prs), len(issues), clones*each)
	}
}

// TestClosesLinksIssues: a PR whose description says "Closes <issue>" is
// linked to that issue on both sides when it opens, and lists it as an
// issue it closes on landing. An unknown issue is refused (E-ISS-01;
// closing on landing comes with landing).
//
//	issue 1 ◄── link ──► PR "Closes <issue 1 short ID>"     Closes: [issue 1]
//	issue 2 (no link)
func TestClosesLinksIssues(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-ISS-01") {
		t.Run(backend, func(t *testing.T) {
			_, svc := setUp(t, "Alice")
			one := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "feat: greet"}))
			two := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: typo"}))
			short := one.ID[len(one.ID)-8:]

			if _, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: greet", Description: "Closes 7ZZZZZZZ"}); !errors.Is(err, api.ErrNotFound) {
				t.Fatalf("unknown issue: %v, want not found", err)
			}
			if prs := must[[]api.PRSummary](t)(svc.ListPRs(ctx, "")); len(prs) != 0 {
				t.Fatalf("refused PR was opened: %+v", prs)
			}

			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: greet", Description: "Says hello.\n\nCloses #" + short}))
			if len(pr.Closes) != 1 || pr.Closes[0] != one.ID || len(pr.Issues) != 1 || pr.Issues[0] != one.ID {
				t.Fatalf("PR closes %v, links %v; want only %s", pr.Closes, pr.Issues, one.ID)
			}
			if got := must[*api.Issue](t)(svc.GetIssue(ctx, one.ID)); len(got.Links) != 1 || got.Links[0] != pr.ID {
				t.Fatalf("issue links %v, want %s", got.Links, pr.ID)
			}
			if got := must[*api.Issue](t)(svc.GetIssue(ctx, two.ID)); len(got.Links) != 0 {
				t.Fatalf("unrelated issue linked: %v", got.Links)
			}
		})
	}
}
