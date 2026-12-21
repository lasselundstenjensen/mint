package system

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestListingIsFast: listing PRs answers in under 1 s on a repository with
// 10k commits and 1k PRs (E-NF-01; tracing a commit comes with trace).
func TestListingIsFast(t *testing.T) {
	eval.Rule(t, "E-NF-01")
	const commits, prs = 10_000, 1_000
	dir, svc := setUp(t, "Alice")
	scaleFixture(t, dir, commits, prs)

	start := time.Now()
	got := must[[]api.PRSummary](t)(svc.ListPRs(ctx, ""))
	took := time.Since(start)
	if len(got) != prs || got[0].State != "approved" {
		t.Fatalf("listed %d PRs, first %+v; want %d approved", len(got), got[0], prs)
	}
	t.Logf("listed %d PRs in %v", prs, took)
	if took > time.Second {
		t.Errorf("listing %d PRs took %v, want under 1 s", prs, took)
	}
}

// scaleFixture adds commits to feat/x and opens prs PRs from it to main,
// each with an opened and an approving review record, in one git
// fast-import run:
//
//	main ── init ── .mint setup
//	                   \
//	feat/x:             x ── c1 ── c2 ── … ── c<commits>
//
//	refs/mint/pr/<id> ── records/<opened>.json
//	                     records/<approved>.json      × prs
func scaleFixture(t *testing.T, dir string, commits, prs int) {
	t.Helper()
	var in strings.Builder
	data := func(s string) { fmt.Fprintf(&in, "data %d\n%s\n", len(s), s) }
	who := "Alice <alice@example.com> 1700000000 +0000"
	for i := 1; i <= commits; i++ {
		fmt.Fprintf(&in, "commit refs/heads/feat/x\ncommitter %s\n", who)
		data(fmt.Sprintf("feat: c%d", i))
		if i == 1 {
			in.WriteString("from refs/heads/feat/x^0\n")
		}
		fmt.Fprintf(&in, "M 100644 inline n.txt\n")
		data(fmt.Sprint(i))
	}
	fmt.Fprintf(&in, "done\n")
	fastImport(t, dir, in.String())

	base := eval.Git(t, dir, "merge-base", "main", "feat/x")
	head := eval.Git(t, dir, "rev-parse", "feat/x")
	alice := core.Actor{Name: "Alice", Email: "alice@example.com", Kind: core.Human}
	bob := core.Actor{Name: "Bob", Email: "bob@example.com", Kind: core.Human}
	in.Reset()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < prs; i++ {
		at = at.Add(time.Minute)
		opened, err := core.Open(newID(t, at), at, alice, core.Opened{Title: fmt.Sprintf("feat: change %d", i),
			SourceBranch: "feat/x", TargetBranch: "main"}, core.Revision{Base: base, Head: head})
		if err != nil {
			t.Fatal(err)
		}
		p, err := core.Replay([]core.Record{opened}, core.Policy{RequiredApprovals: 1})
		if err != nil {
			t.Fatal(err)
		}
		approved, err := p.SubmitReview(newID(t, at.Add(time.Second)), at.Add(time.Second), bob, core.Approve, "")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&in, "commit refs/mint/pr/%s\ncommitter %s\n", p.ID, who)
		data("chore(pr): open " + p.ID)
		for _, r := range []core.Record{opened, approved} {
			js, err := json.MarshalIndent(r, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&in, "M 100644 inline records/%s.json\n", r.ID)
			data(string(js) + "\n")
		}
	}
	fmt.Fprintf(&in, "done\n")
	fastImport(t, dir, in.String())
}

func fastImport(t *testing.T, dir, stream string) {
	t.Helper()
	cmd := exec.Command("git", "fast-import", "--quiet", "--done")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stream)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
}

func newID(t *testing.T, at time.Time) string {
	t.Helper()
	id, err := core.NewID(at)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
