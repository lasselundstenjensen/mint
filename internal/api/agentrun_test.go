package api

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestRecordsNameTheAgentRun: what an agent does during a run names that
// run, and nothing else does (R-AGT-03, R-REV-05).
//
//	context      who acts    the record's run
//	----------   ---------   ----------------
//	in a run     agent       that run
//	in a run     human       none
//	outside      agent       none
func TestRecordsNameTheAgentRun(t *testing.T) {
	eval.Rule(t, "E-AGT-02")
	dir := eval.Repo(t, "Alice")
	if _, err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-qb", "feat/x")
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "add", "x.txt")
	eval.Git(t, dir, "commit", "-qm", "feat: add x")
	svc, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	issue, err := svc.AddIssue(ctx, AddIssueInput{Title: "Add x"})
	if err != nil {
		t.Fatal(err)
	}
	run := core.AgentRun{ID: issue.ID, Version: "1", Model: "claude-opus-5-6", Config: strings.Repeat("a", 64), Issue: issue.ID,
		StartedBy: core.Actor{Name: "Alice", Email: "alice@example.com", Kind: core.Human}}
	var log bytes.Buffer
	inRun := withAgentRun(zerolog.New(&log).WithContext(ctx), run)

	pr, err := svc.OpenPR(inRun, OpenPRInput{Title: "feat: add x", AgentName: "author"})
	if err != nil {
		t.Fatal(err)
	}
	if line := log.String(); !strings.Contains(line, `"run":"`+run.ID+`"`) || !strings.Contains(line, `"by":"author"`) {
		t.Errorf("mint's log does not name the run and the agent: %s", line)
	}
	if _, err := svc.SubmitReview(inRun, ReviewInput{PR: pr.ID, Verdict: "comment", Body: "I am watching."}); err != nil {
		t.Fatal(err)
	}
	if pr, err = svc.SubmitReview(ctx, ReviewInput{PR: pr.ID, Verdict: "comment", Body: "Fine.", AgentName: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	want := AgentRun{ID: run.ID, Version: "1", Model: "claude-opus-5-6", Config: run.Config, Issue: issue.ID,
		StartedBy: Actor{Name: "Alice", Email: "alice@example.com", Kind: "human"}}
	if len(pr.Timeline) != 3 || pr.Timeline[0].Run == nil || *pr.Timeline[0].Run != want {
		t.Fatalf("timeline %+v, want it to start with the agent's run %+v", pr.Timeline, want)
	}
	if pr.Timeline[1].Run != nil || pr.Timeline[2].Run != nil {
		t.Errorf("a human's review or one outside a run names a run: %+v", pr.Timeline)
	}
	if pr, err = svc.SubmitReview(inRun, ReviewInput{PR: pr.ID, Verdict: "comment", Body: "Looks right.", AgentName: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	if last := pr.Reviews[2]; pr.Reviews[1].Run != nil || last.Run == nil || *last.Run != want {
		t.Errorf("reviews %+v, want only the last to name the run", pr.Reviews)
	}
	recs, err := svc.store.Records(ctx, core.KindPR, pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(recs[0])
	if err != nil {
		t.Fatal(err)
	}
	eval.ValidateJSON(t, "record", stored)
}
