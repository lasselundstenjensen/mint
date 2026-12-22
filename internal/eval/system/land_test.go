package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// landFixture makes a repository where main moved on after feat/x
// branched, opens a PR from feat/x that closes an issue, and returns the
// service with Bob as the git identity, ready to review.
//
//	main:    init ── setup ── m1 (other.txt)
//	                   \
//	feat/x:             x ── c1 (a.txt)          PR "feat: add a", Closes <issue>
func landFixture(t *testing.T, change string) (dir string, svc *api.Service, pr *api.PR, issue *api.Issue) {
	t.Helper()
	dir, svc = setUp(t, "Alice")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		eval.Git(t, dir, "add", name)
	}
	write("a.txt", change)
	eval.Git(t, dir, "commit", "-qm", "feat: c1")
	eval.Git(t, dir, "checkout", "-q", "main")
	write("other.txt", "m\n")
	eval.Git(t, dir, "commit", "-qm", "feat: m1")
	eval.Git(t, dir, "checkout", "-q", "feat/x")
	issue = must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: "feat: greet"}))
	pr = must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: add a",
		Description: "Adds a.\n\nCloses " + issue.ID[len(issue.ID)-8:]}))
	eval.Identity(t, dir, "Bob")
	return dir, svc, pr, issue
}

// TestLand: an approved PR lands by rebase onto the moved target: each
// commit keeps its author, gets mint as committer and the trailers, the
// target fast-forwards, the PR is merged with a landing record and the
// issue it closes is closed. An unapproved PR, or landing into the
// checked-out branch, is refused and nothing moves (E-MRG-01, E-MRG-02, E-MRG-08, E-MRG-09, E-ISS-01).
func TestLand(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-01", "E-MRG-02", "E-MRG-08", "E-MRG-09", "E-ISS-01") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr, issue := landFixture(t, "a\n")
			before := eval.Git(t, dir, "rev-parse", "main")
			if _, err := svc.Land(ctx, api.LandInput{PR: pr.ID}); !errors.Is(err, api.ErrRule) {
				t.Fatalf("landing an unapproved PR: %v, want refused", err)
			}
			if eval.Git(t, dir, "rev-parse", "main") != before {
				t.Fatal("refused landing moved main")
			}

			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			eval.Git(t, dir, "checkout", "-q", "main")
			if _, err := svc.Land(ctx, api.LandInput{PR: pr.ID}); !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "checked out") {
				t.Fatalf("landing into the checked-out branch: %v, want refused", err)
			}
			eval.Git(t, dir, "checkout", "-q", "feat/x")
			got := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr.ID}))
			if got.State != "merged" || got.Landing == nil || got.Landing.From != before || len(got.Landing.Commits) != 2 {
				t.Fatalf("landed PR: state %s, landing %+v", got.State, got.Landing)
			}
			tip := eval.Git(t, dir, "rev-parse", "main")
			if tip != got.Landing.To || eval.Git(t, dir, "rev-parse", "main~2") != before {
				t.Fatalf("main %s is not the landed commits on %s", tip, before)
			}
			c := eval.Git(t, dir, "show", "-s", "--format=%an|%cn <%ce>", tip)
			trailers := eval.Git(t, dir, "show", "-s", "--format=%(trailers:only)", tip)
			if c != "Alice|mint <mint@agents.mint.invalid>" || !strings.Contains(trailers, "Mint-PR: "+pr.ID) ||
				!strings.Contains(trailers, "Reviewed-by: Bob <bob@example.com>") || !strings.Contains(trailers, "Mint-Revision: ") {
				t.Errorf("landed commit %q with trailers:\n%s", c, trailers)
			}
			if eval.Git(t, dir, "show", "main:a.txt") != "a" {
				t.Error("a.txt missing on main")
			}
			if is := must[*api.Issue](t)(svc.GetIssue(ctx, issue.ID)); is.State != "closed" {
				t.Errorf("closed issue is %s", is.State)
			}
			ref := "refs/mint/pr/" + pr.ID
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", ref)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", ref+":"+n)))
			}
			if eval.Git(t, dir, "rev-parse", "--abbrev-ref", "HEAD") != "feat/x" || eval.Git(t, dir, "status", "--porcelain") != "" {
				t.Error("landing touched HEAD or the working tree")
			}
		})
	}
}

// TestLandSquash: squash-rebase lands one commit whose message is the PR
// title and description, with the trailers (E-MRG-02, R-MRG-03).
func TestLandSquash(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-02") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr, _ := landFixture(t, "a\n")
			before := eval.Git(t, dir, "rev-parse", "main")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			got := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr.ID, Squash: true}))
			if len(got.Landing.Commits) != 1 || eval.Git(t, dir, "rev-parse", "main^") != before {
				t.Fatalf("squash landed %d commits", len(got.Landing.Commits))
			}
			msg := eval.Git(t, dir, "show", "-s", "--format=%B", "main")
			if !strings.HasPrefix(msg, "feat: add a\n\nAdds a.") || !strings.Contains(msg, "Mint-PR: "+pr.ID) {
				t.Errorf("squash message:\n%s", msg)
			}
		})
	}
}

// TestLandConflict: a PR that conflicts with the target is refused with a
// conflict, the target does not move and the PR stays approved (E-MRG-07).
func TestLandConflict(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-07") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr, _ := landFixture(t, "a\n")
			eval.Git(t, dir, "checkout", "-q", "main")
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			eval.Git(t, dir, "add", "a.txt")
			eval.Git(t, dir, "commit", "-qm", "feat: m2")
			eval.Git(t, dir, "checkout", "-q", "feat/x")
			before := eval.Git(t, dir, "rev-parse", "main")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			_, err := svc.Land(ctx, api.LandInput{PR: pr.ID})
			if !errors.Is(err, api.ErrConflict) || !strings.Contains(err.Error(), "a.txt") {
				t.Fatalf("err = %v, want a conflict in a.txt", err)
			}
			if eval.Git(t, dir, "rev-parse", "main") != before {
				t.Error("conflicting landing moved main")
			}
			if p := must[*api.PR](t)(svc.GetPR(ctx, pr.ID)); p.State != "approved" {
				t.Errorf("PR after refused landing: %s", p.State)
			}
		})
	}
}

// TestLandPreLandChecks: the target's policy lists pre-land checks, and
// landing runs each on the rebased result, not on the PR's branch. A
// passing check is named in the landing record; a failing one refuses
// the landing with its name and output, and main does not move
// (E-MRG-09).
//
//	pre_land_checks on main                 rebased tree has    landing
//	both: test -f other.txt / grep -q a a.txt  a.txt + other.txt   lands, checks listed
//	one:  echo broken; exit 3                  (any)               refused, main unmoved
//
// feat/x alone has no other.txt, so "both" passes only on the rebase.
func TestLandPreLandChecks(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-09") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr, _ := landFixture(t, "a\n")
			setPreLandChecks(t, dir, "    - name: rebased\n      run: test -f other.txt\n    - name: has-a\n      run: grep -q a a.txt\n")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			got := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr.ID}))
			if strings.Join(got.Landing.Checks, ",") != "rebased,has-a" {
				t.Errorf("landing checks = %v, want the pre-land checks", got.Landing.Checks)
			}
			if n := len(strings.Split(eval.Git(t, dir, "worktree", "list"), "\n")); n != 1 {
				t.Errorf("%d worktrees after landing, want the checks' worktree removed", n)
			}
		})
		t.Run(backend+"/failing", func(t *testing.T) {
			dir, svc, pr, _ := landFixture(t, "a\n")
			setPreLandChecks(t, dir, "    - name: broken\n      run: echo broken build; exit 3\n")
			before := eval.Git(t, dir, "rev-parse", "main")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			_, err := svc.Land(ctx, api.LandInput{PR: pr.ID})
			if !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "broken") || !strings.Contains(err.Error(), "broken build") {
				t.Fatalf("err = %v, want the failing check refused with its output", err)
			}
			if eval.Git(t, dir, "rev-parse", "main") != before {
				t.Error("failing pre-land check moved main")
			}
			if p := must[*api.PR](t)(svc.GetPR(ctx, pr.ID)); p.State != "approved" {
				t.Errorf("PR is %s after a failing check, want approved", p.State)
			}
		})
	}
}

// setPreLandChecks commits a policy on main whose pre_land_checks hold
// items (YAML list entries), then returns to feat/x.
func setPreLandChecks(t *testing.T, dir, items string) {
	t.Helper()
	eval.Git(t, dir, "checkout", "-q", "main")
	path := filepath.Join(dir, ".mint", "policy.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	policy := strings.Replace(string(data), "pre_land_checks: []\n", "pre_land_checks:\n"+items, 1)
	if policy == string(data) {
		t.Fatal("policy.yaml has no empty pre_land_checks to fill")
	}
	if err := os.WriteFile(path, []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	eval.Git(t, dir, "commit", "-qam", "chore: add pre-land checks")
	eval.Git(t, dir, "checkout", "-q", "feat/x")
}

// TestLandPatchChanged: when the rebase merges cleanly but changes the
// patch (main edited a line inside the PR's diff context), landing is
// refused, main stays put, and the rebased result becomes revision 2 on
// refs/mint/rebased/<PR>/2, without trailers, leaving feat/x untouched.
// Revision 2 needs a new approval, and then lands as it is (E-MRG-05).
//
//	a.txt      base     main (m1)   feat/x (c1)   rebased revision 2
//	line 1     1        one         1             one
//	line 3     3        3           three         three
//
// Line 1 sits in the three lines of context around line 3, so the
// rebased commit's patch-id differs from c1's.
func TestLandPatchChanged(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-05") {
		t.Run(backend, func(t *testing.T) {
			dir, svc := setUp(t, "Alice")
			write := func(content, msg string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
				eval.Git(t, dir, "commit", "-qam", msg)
			}
			eval.Git(t, dir, "checkout", "-q", "main")
			if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n2\n3\n4\n5\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			eval.Git(t, dir, "add", "a.txt")
			eval.Git(t, dir, "commit", "-qm", "feat: base")
			eval.Git(t, dir, "checkout", "-q", "-B", "feat/x")
			write("1\n2\nthree\n4\n5\n", "feat: c1")
			eval.Git(t, dir, "checkout", "-q", "main")
			write("one\n2\n3\n4\n5\n", "feat: m1")
			eval.Git(t, dir, "checkout", "-q", "feat/x")
			pr := must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: three"}))
			source := eval.Git(t, dir, "rev-parse", "feat/x")
			eval.Identity(t, dir, "Bob")
			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			before := eval.Git(t, dir, "rev-parse", "main")

			_, err := svc.Land(ctx, api.LandInput{PR: pr.ID})
			if !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), "revision 2") {
				t.Fatalf("err = %v, want refused with a new revision 2", err)
			}
			if eval.Git(t, dir, "rev-parse", "main") != before || eval.Git(t, dir, "rev-parse", "feat/x") != source {
				t.Fatal("refused landing moved main or feat/x")
			}
			got := must[*api.PR](t)(svc.GetPR(ctx, pr.ID))
			ref := "refs/mint/rebased/" + pr.ID + "/2"
			if got.Revision != 2 || got.State == "approved" || got.Revisions[1].Head != eval.Git(t, dir, "rev-parse", ref) ||
				got.Revisions[1].Base != before {
				t.Fatalf("after refusal: revision %d, state %s, revisions %+v", got.Revision, got.State, got.Revisions)
			}
			if eval.Git(t, dir, "show", ref+":a.txt") != "one\n2\nthree\n4\n5" ||
				eval.Git(t, dir, "show", "-s", "--format=%(trailers:only)", ref) != "" {
				t.Error("revision 2 is not the clean rebase of c1 onto main")
			}
			prRef := "refs/mint/pr/" + pr.ID
			for _, n := range strings.Fields(eval.Git(t, dir, "ls-tree", "--name-only", "-r", prRef)) {
				eval.ValidateJSON(t, "record", []byte(eval.Git(t, dir, "cat-file", "-p", prRef+":"+n)))
			}

			must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "approve"}))
			landed := must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr.ID}))
			if landed.State != "merged" || landed.Landing.Revision != 2 || eval.Git(t, dir, "rev-parse", "main^") != before {
				t.Fatalf("revision 2 did not land: %+v", landed.Landing)
			}
		})
	}
}
