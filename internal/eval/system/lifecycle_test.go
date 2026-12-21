package system

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

var ctx = context.Background()

// clone is one person's working copy.
type clone struct {
	t   *testing.T
	dir string
	svc *api.Service
}

func newClone(t *testing.T, remote, name string) *clone {
	dir := t.TempDir()
	// --no-local fetches through git's transport instead of hard-linking the
	// remote's object files, which fails if a detached git gc is writing a
	// pack in the remote at the same time.
	eval.Git(t, dir, "clone", "-q", "--no-local", remote, ".")
	eval.Identity(t, dir, name)
	if _, err := api.Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "fetch", "-q") // records arrive once the refspec is set
	svc, err := api.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return &clone{t, dir, svc}
}

func (c *clone) git(args ...string) string { return eval.Git(c.t, c.dir, args...) }

// recordRefs maps every refs/mint/* ref to its tip.
func (c *clone) recordRefs() map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(c.git("for-each-ref", "--format=%(refname) %(objectname)", "refs/mint/"), "\n") {
		if ref, sha, ok := strings.Cut(l, " "); ok {
			out[ref] = sha
		}
	}
	return out
}

// appendOnly fails if any record ref moved other than forward (E-CORE-04).
func (c *clone) appendOnly(before map[string]string) {
	c.t.Helper()
	for ref, old := range before {
		now := c.recordRefs()[ref]
		if now == "" {
			c.t.Fatalf("%s was deleted", ref)
		}
		c.git("merge-base", "--is-ancestor", old, now)
	}
}

// TestLifecycleOffline runs the PR and review lifecycle that exists so far
// across two clones that share only a local bare remote, with no network
// (E-CORE-02), and checks storage invariants after every step.
func TestLifecycleOffline(t *testing.T) {
	eval.Rule(t, "E-CORE-02")
	for _, backend := range eval.Backends(t, "E-CORE-04", "E-CORE-05") {
		t.Run(backend, func(t *testing.T) {
			remote := t.TempDir()
			eval.Git(t, remote, "init", "-q", "--bare", "-b", "main")
			seed := eval.Repo(t, "Alice")
			eval.Git(t, seed, "remote", "add", "origin", remote)
			if _, err := api.Init(ctx, seed); err != nil {
				t.Fatal(err)
			}
			eval.Git(t, seed, "push", "-q", "origin", "main")

			alice := newClone(t, remote, "Alice")
			alice.git("checkout", "-q", "-b", "feat/greet")
			alice.git("commit", "-q", "--allow-empty", "-m", "feat: greet")
			alice.git("push", "-q", "origin", "feat/greet")
			pr, err := alice.svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: greet", Description: "Says hello."})
			if err != nil {
				t.Fatal(err)
			}
			alice.git("push", "-q", "origin", "refs/mint/*:refs/mint/*")

			bob := newClone(t, remote, "Bob")
			before := bob.recordRefs()
			p, err := bob.svc.GetPR(ctx, pr.ID)
			if err != nil {
				t.Fatalf("bob cannot see the PR: %v", err)
			}
			bob.git("checkout", "-q", "feat/greet")
			if p, err = bob.svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "request-changes", Body: "Say hello to the world."}); err != nil || p.State != "changes-requested" {
				t.Fatalf("request changes: %+v %v", p, err)
			}
			bob.appendOnly(before)
			bob.git("push", "-q", "origin", "refs/mint/*:refs/mint/*")

			alice.git("fetch", "-q")
			alice.git("commit", "-q", "--allow-empty", "-m", "fix: greet the world")
			alice.git("push", "-q", "origin", "feat/greet")
			before = alice.recordRefs()
			if p, err = alice.svc.UpdatePR(ctx, pr.ID, ""); err != nil || p.Revision != 2 || p.State != "open" {
				t.Fatalf("revise: %+v %v", p, err)
			}
			alice.appendOnly(before)
			alice.git("push", "-q", "origin", "refs/mint/*:refs/mint/*")

			bob.git("fetch", "-q")
			bob.git("checkout", "-q", "-B", "feat/greet", "origin/feat/greet")
			if p, err = bob.svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}); err != nil || p.State != "approved" {
				t.Fatalf("approve: %+v %v", p, err)
			}
			if len(p.Timeline) != 4 {
				t.Fatalf("timeline has %d events, want 4", len(p.Timeline))
			}

			// Target branch: linear, never rewritten (E-CORE-04).
			if merges := bob.git("rev-list", "--merges", "origin/main"); merges != "" {
				t.Fatalf("merge commits on main: %s", merges)
			}
			// Every commit mint made is a Conventional Commit (E-CORE-05).
			for _, c := range []*clone{alice, bob} {
				lintMintCommits(t, c)
				eval.Git(t, c.dir, "fsck", "--no-progress")
			}
		})
	}
}

// lintMintCommits checks every commit on record refs and every commit mint
// init made on main.
func lintMintCommits(t *testing.T, c *clone) {
	t.Helper()
	revs := c.git("rev-list", "--glob=refs/mint/*")
	revs += "\n" + c.git("log", "--format=%H", "--grep=Created by mint init.", "main")
	for _, sha := range strings.Fields(revs) {
		msg := c.git("log", "-1", "--format=%B", sha)
		if err := core.CheckCommitMessage(msg); err != nil {
			t.Errorf("commit %s: %v\n%s", sha[:12], err, msg)
		}
	}
}

// TestRecordsReadableWithPlainGit reads records with git alone and checks
// them against the documented schema, without mint's decoding code
// (E-CORE-03, E-REC-01).
func TestRecordsReadableWithPlainGit(t *testing.T) {
	eval.Rule(t, "E-CORE-03")
	for _, backend := range eval.Backends(t, "E-REC-01") {
		t.Run(backend, func(t *testing.T) {
			dir := eval.Repo(t, "Alice")
			if _, err := api.Init(ctx, dir); err != nil {
				t.Fatal(err)
			}
			eval.Git(t, dir, "checkout", "-q", "-b", "feat/x")
			eval.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: x")
			svc, err := api.Open(ctx, dir)
			if err != nil {
				t.Fatal(err)
			}
			pr, err := svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: x"})
			if err != nil {
				t.Fatal(err)
			}
			eval.Git(t, dir, "config", "user.name", "Bob")
			eval.Git(t, dir, "config", "user.email", "bob@example.com")
			if _, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve", AgentName: "reviewer"}); err != nil {
				t.Fatal(err)
			}
			ref := "refs/mint/pr/" + pr.ID
			names := strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref))
			if len(names) != 2 {
				t.Fatalf("want 2 record files, got %v", names)
			}
			heads := map[string]bool{}
			for _, n := range names {
				data := eval.Git(t, dir, "cat-file", "-p", ref+":"+n)
				eval.ValidateJSON(t, "record", []byte(data))
				var r struct {
					Type     string
					Actor    struct{ Kind string }
					Revision *struct{ Head string }
					Review   *struct{ Head string }
				}
				json.Unmarshal([]byte(data), &r)
				if r.Revision != nil {
					heads[r.Revision.Head] = true
				}
				if r.Review != nil {
					if !heads[r.Review.Head] {
						t.Errorf("review names %s, not a recorded revision", r.Review.Head)
					}
					if r.Actor.Kind != "agent" {
						t.Errorf("agent review recorded as %q", r.Actor.Kind)
					}
					eval.Git(t, dir, "cat-file", "-e", r.Review.Head+"^{commit}")
				}
			}
		})
	}
}

// gitIn runs git with stdin and returns stdout.
func gitIn(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

// gitOut runs git and returns its combined output and error.
func gitOut(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	return string(out), err
}
