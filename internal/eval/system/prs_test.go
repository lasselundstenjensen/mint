package system

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lines(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// codePR makes a repository whose feat/x branch changes real files, opens a
// PR as Alice, and switches the identity to Bob for reviewing.
func codePR(t *testing.T) (string, *api.Service, *api.PR) {
	t.Helper()
	dir := eval.Repo(t, "Alice")
	write(t, dir, "a.txt", lines(1, 30))
	write(t, dir, "old.txt", "keep me\n")
	eval.Git(t, dir, "add", ".")
	eval.Git(t, dir, "commit", "-qm", "chore: add files")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	write(t, dir, "a.txt", strings.Replace(lines(1, 30), "line 20\n", "line twenty\n", 1))
	write(t, dir, "new.txt", "hello\n")
	eval.Git(t, dir, "mv", "old.txt", "renamed.txt")
	eval.Git(t, dir, "add", ".")
	eval.Git(t, dir, "commit", "-qm", "feat: change files")
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: change files"}))
	eval.Identity(t, dir, "Bob")
	return dir, svc, pr
}

// revise commits on feat/x as Alice and records the new revision.
func revise(t *testing.T, dir string, svc *api.Service, pr string, files map[string]string) *api.PR {
	t.Helper()
	eval.Identity(t, dir, "Alice")
	for n, c := range files {
		write(t, dir, n, c)
	}
	eval.Git(t, dir, "commit", "-qam", "fix: address review")
	p := must[*api.PR](t)(svc.UpdatePR(ctx, pr, ""))
	eval.Identity(t, dir, "Bob")
	return p
}

// TestDiffAndInterdiffMatchGit checks R-PR-05 and that old revisions stay
// reachable (E-PR-02, E-PR-03).
func TestDiffAndInterdiffMatchGit(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-PR-02", "E-PR-03") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr := codePR(t)
			d := must[*api.Diff](t)(svc.Diff(ctx, pr.ID, 0))
			r1 := pr.Revisions[0]
			if d.Patch != eval.Git(t, dir, "diff", "--no-color", "--find-renames", r1.Base, r1.Head)+"\n" {
				t.Fatalf("diff differs from git diff:\n%s", d.Patch)
			}
			got := map[string]string{}
			for _, f := range d.Files {
				got[f.Path] = fmt.Sprintf("%s %d %d %s", f.Status, f.Additions, f.Deletions, f.OldPath)
			}
			want := map[string]string{"a.txt": "modified 1 1 ", "new.txt": "added 1 0 ", "renamed.txt": "renamed 0 0 old.txt"}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("files %v, want %v", got, want)
			}

			p := revise(t, dir, svc, pr.ID, map[string]string{"new.txt": "hello, world\n"})
			r2 := p.Revisions[1]
			id := must[*api.Diff](t)(svc.Interdiff(ctx, pr.ID, 1, 2))
			if id.Patch != eval.Git(t, dir, "diff", "--no-color", "--find-renames", r1.Head, r2.Head)+"\n" || len(id.Files) != 1 {
				t.Fatalf("interdiff differs from git diff:\n%s", id.Patch)
			}
			// Revision 1 still resolves and diffs after revision 2 (E-PR-02).
			eval.Git(t, dir, "cat-file", "-e", r1.Head+"^{commit}")
			if d1 := must[*api.Diff](t)(svc.Diff(ctx, pr.ID, 1)); d1.To != r1.Head || d1.Patch != d.Patch {
				t.Fatal("revision 1 diff changed after revision 2")
			}
			if _, err := svc.Diff(ctx, pr.ID, 3); !errors.Is(err, api.ErrNotFound) {
				t.Fatalf("missing revision: %v", err)
			}
		})
	}
}

// TestAnchoredComments checks R-REV-02: anchors point into the revision's
// diff, and on a later revision they move with their lines or are
// outdated, never silently (E-REV-01).
func TestAnchoredComments(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-REV-01", "E-REC-01") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr := codePR(t)
			bad := map[string]api.CommentInput{
				"outside the diff": {Path: "a.txt", StartLine: 2, Body: "x"},
				"unchanged file":   {Path: "nope.txt", StartLine: 1, Body: "x"},
				"bad range":        {Path: "a.txt", StartLine: 20, EndLine: 19, Body: "x"},
				"empty body":       {Path: "a.txt", StartLine: 20, Body: " "},
			}
			for name, c := range bad {
				if _, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment", Comments: []api.CommentInput{c}}); !errors.Is(err, api.ErrRule) {
					t.Errorf("%s: %v", name, err)
				}
			}
			p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "request-changes", Comments: []api.CommentInput{
				{Path: "a.txt", StartLine: 20, Body: "Spell it as a number."},
				{Path: "a.txt", StartLine: 21, EndLine: 23, Body: "Context lines are fine too."},
				{Path: "new.txt", StartLine: 1, Body: "Greet the world."},
			}}))
			c := p.Reviews[0].Comments
			if len(c) != 3 || c[0].Commit != pr.Revisions[0].Head || c[0].Outdated || c[0].CurrentStartLine != 20 {
				t.Fatalf("comments on revision 1: %+v", c)
			}

			// Revision 2 inserts two lines at the top of a.txt and rewrites new.txt.
			p = revise(t, dir, svc, pr.ID, map[string]string{
				"a.txt":   "top 1\ntop 2\n" + strings.Replace(lines(1, 30), "line 20\n", "line twenty\n", 1),
				"new.txt": "hello, world\n",
			})
			c = p.Reviews[0].Comments
			if c[0].Outdated || c[0].StartLine != 20 || c[0].CurrentStartLine != 22 || c[1].CurrentStartLine != 23 || c[1].CurrentEndLine != 25 {
				t.Fatalf("shifted comments: %+v", c[:2])
			}
			if !c[2].Outdated || c[2].CurrentStartLine != 0 {
				t.Fatalf("comment on changed line must be outdated: %+v", c[2])
			}
			ref := "refs/mint/pr/" + pr.ID
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", ref+":"+n)))
			}
		})
	}
}

// TestNewRevisionDropsApprovals checks R-REV-03 through the API (E-REV-02).
func TestNewRevisionDropsApprovals(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-REV-02") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr := codePR(t)
			if p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"})); p.State != "approved" {
				t.Fatalf("approve: %s", p.State)
			}
			p := revise(t, dir, svc, pr.ID, map[string]string{"new.txt": "changed\n"})
			if p.State != "open" || p.Reviews[0].Current {
				t.Fatalf("approval of revision 1 still counts on revision 2: %s %+v", p.State, p.Reviews[0])
			}
		})
	}
}

// TestStateTransitionsThroughAPI checks close, reopen, draft and ready
// (E-PR-01) and review edits and retractions (R-REV-04).
func TestStateTransitionsThroughAPI(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-PR-01") {
		t.Run(backend, func(t *testing.T) {
			_, svc, pr := codePR(t)
			steps := []struct{ action, state string }{
				{"draft", "draft"}, {"ready", "open"}, {"close", "closed"}, {"reopen", "open"},
			}
			for _, s := range steps {
				if p := must[*api.PR](t)(svc.ActOnPR(ctx, pr.ID, s.action, "")); p.State != s.state {
					t.Fatalf("%s: %s, want %s", s.action, p.State, s.state)
				}
			}
			for _, a := range []string{"reopen", "ready", "merge", "land"} {
				if _, err := svc.ActOnPR(ctx, pr.ID, a, ""); !errors.Is(err, api.ErrRule) {
					t.Errorf("%s on an open PR: %v", a, err)
				}
			}
			p := must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "request-changes", Body: "No."}))
			p = must[*api.PR](t)(svc.AmendReview(ctx, api.AmendInput{PR: pr.ID, Review: p.Reviews[0].ID, Retract: true}))
			if p.State != "open" || !p.Reviews[0].Retracted || len(p.Reviews[0].Amendments) != 1 {
				t.Fatalf("retract: %s %+v", p.State, p.Reviews[0])
			}
		})
	}
}

// TestConcurrentEditsFromTwoClones checks R-PR-07: two clones change the
// same PR offline; sync keeps every record from both, and a record that
// differs on both sides is an explicit conflict (E-CORE-08).
func TestConcurrentEditsFromTwoClones(t *testing.T) {
	eval.Rule(t, "E-CORE-08")
	remote := t.TempDir()
	eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
	seed := eval.Repo(t, "Alice")
	eval.Git(t, seed, "remote", "add", "origin", remote)
	if _, err := api.Init(ctx, seed); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, seed, "push", "-q", "origin", "main")
	alice := newClone(t, remote, "Alice")
	alice.git("checkout", "-q", "-b", "feat/x")
	alice.git("commit", "-q", "--allow-empty", "-m", "feat: x")
	alice.git("push", "-q", "origin", "feat/x")
	pr := must[*api.PR](t)(alice.svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"}))
	if r := must[*api.SyncResult](t)(alice.svc.Sync(ctx, "origin")); !r.Pushed {
		t.Fatalf("first sync: %+v", r)
	}

	bob, carol := newClone(t, remote, "Bob"), newClone(t, remote, "Carol")
	for _, c := range []*clone{bob, carol} {
		c.git("checkout", "-q", "feat/x")
	}
	// Both review while offline, from the same starting point.
	must[*api.PR](t)(bob.svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment", Body: "Bob was here."}))
	must[*api.PR](t)(carol.svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
	must[*api.Issue](t)(carol.svc.AddIssue(ctx, api.AddIssueInput{Title: "chore: follow up"}))

	before := bob.recordRefs()
	if r := must[*api.SyncResult](t)(bob.svc.Sync(ctx, "origin")); !r.Pushed || len(r.Merged) != 0 {
		t.Fatalf("bob sync: %+v", r)
	}
	// A plain push from Carol is refused, never forced (R-CORE-04) ...
	if out, err := carolPush(carol); err == nil {
		t.Fatalf("diverged push was accepted: %s", out)
	}
	// ... and sync merges both sets of records.
	r := must[*api.SyncResult](t)(carol.svc.Sync(ctx, "origin"))
	if !r.Pushed || len(r.Merged) != 1 || r.Merged[0] != "pr/"+pr.ID || len(r.Conflicts) != 0 {
		t.Fatalf("carol sync: %+v", r)
	}
	must[*api.SyncResult](t)(bob.svc.Sync(ctx, "origin"))
	bob.appendOnly(before)
	for _, c := range []*clone{bob, carol} {
		p := must[*api.PR](t)(c.svc.GetPR(ctx, pr.ID))
		if len(p.Reviews) != 2 || p.State != "approved" || len(p.Timeline) != 3 {
			t.Fatalf("%s sees %d reviews, state %s", c.dir, len(p.Reviews), p.State)
		}
		if n := len(must[[]api.IssueSummary](t)(c.svc.ListIssues(ctx, api.IssueFilter{}))); n != 1 {
			t.Fatalf("%s sees %d issues", c.dir, n)
		}
		lintMintCommits(t, c)
		c.git("fsck", "--no-progress")
	}

	// Tamper with one record in Bob's clone: the same file now differs.
	ref := "refs/mint/pr/" + pr.ID
	name := strings.Fields(bob.git("ls-tree", "--name-only", "-r", ref))[0]
	tip := bob.git("rev-parse", ref)
	blob := strings.TrimSpace(gitIn(t, bob.dir, "edited", "hash-object", "-w", "--stdin"))
	idx := filepath.Join(t.TempDir(), "index")
	for _, args := range [][]string{{"read-tree", tip}, {"update-index", "--cacheinfo", "100644," + blob + "," + name}} {
		if out, err := gitEnv(bob.dir, "GIT_INDEX_FILE="+idx, args...); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	tree, err := gitEnv(bob.dir, "GIT_INDEX_FILE="+idx, "write-tree")
	if err != nil {
		t.Fatal(tree)
	}
	tree = strings.TrimSpace(tree)
	bad := bob.git("commit-tree", tree, "-p", tip, "-m", "chore: tamper")
	bob.git("update-ref", ref, bad, tip)
	must[*api.PR](t)(carol.svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment", Body: "More."}))
	must[*api.SyncResult](t)(carol.svc.Sync(ctx, "origin"))
	remoteTip := eval.Git(t, remote, "rev-parse", ref)
	issue := must[*api.Issue](t)(bob.svc.AddIssue(ctx, api.AddIssueInput{Title: "fix: something else"}))
	r, err = bob.svc.Sync(ctx, "origin")
	if !errors.Is(err, api.ErrConflict) || len(r.Conflicts) != 1 || !r.Pushed {
		t.Fatalf("tampered record: %+v %v", r, err)
	}
	if bob.git("rev-parse", ref) != bad || eval.Git(t, remote, "rev-parse", ref) != remoteTip {
		t.Fatal("a conflicting item was changed")
	}
	// The conflict holds back that PR only: Bob's new issue still gets out.
	must[*api.SyncResult](t)(carol.svc.Sync(ctx, "origin"))
	must[*api.Issue](t)(carol.svc.GetIssue(ctx, issue.ID))
}

func carolPush(c *clone) (string, error) {
	out, err := gitOut(c.dir, "push", "origin", "refs/mint/*:refs/mint/*")
	return out, err
}

func gitEnv(dir, env string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), env)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestCommentsIgnoreUserDiffConfig: a reviewer's git config must not change
// which lines can be commented on. diff.noprefix drops the a/ and b/
// prefixes from git diff output, so a file in a directory named "b" would
// lose part of its path if mint relied on the default prefixes.
func TestCommentsIgnoreUserDiffConfig(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-REV-01") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr := codePR(t)
			eval.Identity(t, dir, "Alice")
			write(t, dir, "b/x.txt", "one\n")
			eval.Git(t, dir, "add", ".")
			eval.Git(t, dir, "commit", "-qm", "feat: add b/x.txt")
			must[*api.PR](t)(svc.UpdatePR(ctx, pr.ID, ""))
			eval.Identity(t, dir, "Bob")
			eval.Git(t, dir, "config", "diff.noprefix", "true")
			_, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment",
				Comments: []api.CommentInput{{Path: "b/x.txt", StartLine: 1, Body: "x"}}})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestCheckResultsFromAnyRunner: any runner records check results through
// the API; a result counts only for the current revision's head (R-CHK-01,
// R-CHK-02).
func TestCheckResultsFromAnyRunner(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-CHK-01") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr := codePR(t)
			head := pr.Revisions[0].Head
			p := must[*api.PR](t)(svc.RecordCheck(ctx, api.CheckInput{PR: pr.ID, Name: "test", Status: "pass",
				Head: head, Log: "https://ci.example/runs/1", AgentName: "ci"}))
			if len(p.Checks) != 1 || p.Checks[0].Name != "test" || p.Checks[0].Status != "pass" ||
				p.Checks[0].Log != "https://ci.example/runs/1" || p.Checks[0].Actor.Kind != "agent" {
				t.Fatalf("checks: %+v", p.Checks)
			}
			p = revise(t, dir, svc, pr.ID, map[string]string{"a.txt": "changed\n"})
			if len(p.Checks) != 0 {
				t.Errorf("checks after a new revision: %+v", p.Checks)
			}
			_, err := svc.RecordCheck(ctx, api.CheckInput{PR: pr.ID, Name: "test", Status: "pass", Head: head})
			if !errors.Is(err, api.ErrRule) {
				t.Errorf("result for the old revision: %v, want a rule violation", err)
			}
			ref := "refs/mint/pr/" + pr.ID
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", ref+":"+n)))
			}
		})
	}
}

// TestDiffLines: the diff's lines land on the right file for every kind
// of change (R-PR-05).
//
//	file       change                  lines (- removed, + added)
//	gone.txt   deleted                 -gone
//	kind       file becomes a symlink  -file +target
//	new.txt    moved from old.txt      (none)
//	raw.bin    binary added            (none)
//	text.txt   last line changed       -b +c
func TestDiffLines(t *testing.T) {
	eval.Rule(t, "E-PR-03")
	dir := eval.Repo(t, "Alice")
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "gone.txt", "gone\n")
	write(t, dir, "kind", "file\n")
	write(t, dir, "old.txt", "one\ntwo\nthree\n")
	write(t, dir, "text.txt", "a\nb\n")
	eval.Git(t, dir, "add", ".")
	eval.Git(t, dir, "commit", "-qm", "feat: add files")
	eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
	eval.Git(t, dir, "rm", "-q", "gone.txt", "kind")
	eval.Git(t, dir, "mv", "old.txt", "new.txt")
	if err := os.Symlink("target", filepath.Join(dir, "kind")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "raw.bin", "\x00\x01")
	write(t, dir, "text.txt", "a\nc\n")
	eval.Git(t, dir, "add", ".")
	eval.Git(t, dir, "commit", "-qm", "feat: change files")
	svc := must[*api.Service](t)(api.Open(ctx, dir))
	pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: change files"}))

	got := map[string]string{}
	for _, f := range must[*api.Diff](t)(svc.Diff(ctx, pr.ID, 0)).Files {
		var changed []string
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				switch l.Kind {
				case "removed":
					changed = append(changed, "-"+l.Text)
				case "added":
					changed = append(changed, "+"+l.Text)
				}
			}
		}
		got[f.Path] = strings.Join(changed, " ")
	}
	want := map[string]string{"gone.txt": "-gone", "kind": "-file +target", "new.txt": "", "raw.bin": "", "text.txt": "-b +c"}
	if !maps.Equal(got, want) {
		t.Errorf("changed lines\n%q, want\n%q", got, want)
	}
}
