package core

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestTrailers: a landed commit's message gets Mint-PR, Mint-Revision, one
// Reviewed-by per approver and Mint-Agent for agent-authored commits,
// after any trailers it already has (R-MRG-02). git reads them back.
//
//	feat: add login                  feat: add login
//
//	Adds the form.          ──►      Adds the form.
//
//	Co-Authored-By: Al <al@x>        Co-Authored-By: Al <al@x>
//	                                 Mint-PR: 01J...
//	                                 Mint-Revision: <head of the approved revision>
//	                                 Reviewed-by: Bob <bob@example.com>
//	                                 Mint-Agent: author@1.0
func TestTrailers(t *testing.T) {
	eval.Rule(t, "E-MRG-02")
	tr := Trailers{PR: "01JPR", Revision: "h1", ReviewedBy: []string{"Bob <bob@example.com>", "Carol <carol@example.com>"}, Agent: "author@1.0"}
	cases := map[string]string{
		"subject only":       "feat: add login",
		"with body":          "feat: add login\n\nAdds the form.\n",
		"existing trailers":  "feat: add login\n\nAdds the form.\n\nCo-Authored-By: Al <al@example.com>\n",
		"body like trailers": "feat: add login\n\nNote: this is prose, not a trailer block\nbecause this line is not one.\n",
	}
	want := []string{"Mint-PR: 01JPR", "Mint-Revision: h1", "Reviewed-by: Bob <bob@example.com>",
		"Reviewed-by: Carol <carol@example.com>", "Mint-Agent: author@1.0"}
	for name, msg := range cases {
		got := tr.AddTo(msg)
		cmd := exec.Command("git", "interpret-trailers", "--parse")
		cmd.Stdin = strings.NewReader(got)
		parsed, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(parsed), w+"\n") {
				t.Errorf("%s: git does not read trailer %q from:\n%s", name, w, got)
			}
		}
		if name == "existing trailers" && !strings.Contains(string(parsed), "Co-Authored-By: Al <al@example.com>") {
			t.Errorf("%s: existing trailer lost:\n%s", name, got)
		}
		if !strings.HasPrefix(got, strings.TrimRight(msg, "\n")) {
			t.Errorf("%s: message text changed:\n%s", name, got)
		}
		if back := ParseTrailers(got); back.PR != tr.PR || back.Revision != tr.Revision || len(back.ReviewedBy) != 2 ||
			back.ReviewedBy[1] != "Carol <carol@example.com>" || back.Agent != tr.Agent {
			t.Errorf("%s: parsed back as %+v", name, back)
		}
	}
	if (Trailers{PR: "x", Revision: "h"}).AddTo("fix: y") != "fix: y\n\nMint-PR: x\nMint-Revision: h\n" {
		t.Error("no approvers and no agent: only Mint-PR and Mint-Revision")
	}
}

// TestApprovers: the approvers of the current revision, in the order they
// approved, without retracted or superseded approvals.
func TestApprovers(t *testing.T) {
	eval.Rule(t, "E-MRG-02")
	recs := openPR(t)
	at := t0
	for _, s := range []step{approveBy(carol), approveBy(bob)} {
		at = at.Add(time.Minute)
		r, err := s(replay(t, recs), id(t, at), at)
		if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, r)
	}
	at = at.Add(time.Minute)
	r, _ := replay(t, recs).SubmitReview(id(t, at), at, carol, RequestChanges, "wait")
	recs = append(recs, r)
	p := replay(t, recs)
	if got := p.Approvers(); len(got) != 1 || got[0] != bob {
		t.Errorf("approvers: %+v, want only Bob", got)
	}
	if tr := TrailersFor(p, ""); tr.PR != p.ID || tr.Revision != "h1" || len(tr.ReviewedBy) != 1 || tr.ReviewedBy[0] != "Bob <bob@example.com>" {
		t.Errorf("trailers: %+v", tr)
	}
}

// TestTrailersNameTheAgent: the author's email leads to the agent's records
// in the PR, and its latest run there to the version (R-MRG-02).
//
//	records: fixer ran as 1, then as 2; helper worked outside a run
func TestTrailersNameTheAgent(t *testing.T) {
	eval.Rule(t, "E-MRG-02")
	fixer, helper := Actor{Name: "fixer", Email: "fixer@x", Kind: Agent}, Actor{Name: "helper", Email: "helper@x", Kind: Agent}
	p := replay(t, openPR(t))
	p.Records = append(p.Records, Record{Actor: fixer, Run: &AgentRun{Version: "1"}}, Record{Actor: fixer, Run: &AgentRun{Version: "2"}},
		Record{Actor: fixer}, Record{Actor: helper})
	for email, want := range map[string]string{"fixer@x": "fixer@2", "helper@x": "helper", p.Author.Email: "", "other@x": ""} {
		if got := TrailersFor(p, email).Agent; got != want {
			t.Errorf("a commit by %s names %q, want %q", email, got, want)
		}
	}
}
