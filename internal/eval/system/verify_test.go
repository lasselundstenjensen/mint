package system

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/backend/local"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestVerify plants commits on main between two honest landings and checks
// that Verify flags exactly the planted ones, each for the right reason
// (R-MRG-05). See landFixture for the start:
//
//	main:  ... m1 ── PR 1, rebased (2 commits) ── planted ... ── PR 2, squashed
//	       └ since: commits up to here are not checked
//
//	planted commit                               committer   why it is flagged
//	------------------------------------------   ---------   ----------------------
//	a direct commit                              Alice       no trailer
//	a policy change                              Alice       no trailer
//	an eval baseline change                      Alice       no trailer
//	other content under PR 1's trailers          "mint"      PR 1 did not land it
//	trailers naming a PR that does not exist     "mint"      no such PR
//	other content under PR 3's trailers, with    "mint"      not the approved patch
//	  a landing record forged for it
//	the same for PR 4, which nobody approved     "mint"      nobody approved it
func TestVerify(t *testing.T) {
	for _, backend := range eval.Backends(t, "E-MRG-04") {
		t.Run(backend, func(t *testing.T) {
			dir, svc, pr1, _ := landFixture(t, "a\n")
			since := eval.Git(t, dir, "rev-parse", "main")
			approve := func(id string) {
				t.Helper()
				eval.Identity(t, dir, "Bob")
				must[*api.PR](t)(svc.SubmitReview(ctx, api.ReviewInput{PR: id, Verdict: "approve"}))
			}
			// openPR opens a PR as Alice that adds one file on top of main.
			openPR := func(branch string) *api.PR {
				t.Helper()
				eval.Identity(t, dir, "Alice")
				eval.Git(t, dir, "checkout", "-q", "-b", branch, "main")
				write(t, dir, branch+".txt", branch+"\n")
				eval.Git(t, dir, "add", ".")
				eval.Git(t, dir, "commit", "-qm", "feat: "+branch)
				return must[*api.PR](t)(svc.OpenPR(ctx, api.OpenPRInput{Title: "feat: " + branch, Description: "Adds a file."}))
			}
			want := map[string]string{} // planted commit: part of the reason
			// plant commits a file straight onto main and returns the commit.
			plant := func(path, message, committer, reason string) string {
				t.Helper()
				eval.Git(t, dir, "checkout", "-q", "main")
				eval.Identity(t, dir, "Alice")
				if err := os.MkdirAll(dir+"/evals", 0o755); err != nil {
					t.Fatal(err)
				}
				old, _ := os.ReadFile(dir + "/" + path)
				write(t, dir, path, string(old)+"# planted\n")
				eval.Git(t, dir, "add", ".")
				cmd := exec.Command("git", "-C", dir, "commit", "-qm", message)
				if cmd.Env = os.Environ(); committer == "mint" {
					cmd.Env = append(cmd.Env, "GIT_COMMITTER_NAME=mint", "GIT_COMMITTER_EMAIL=mint@agents.mint.invalid")
				}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
				sha := eval.Git(t, dir, "rev-parse", "main")
				want[sha] = reason
				return sha
			}

			approve(pr1.ID)
			must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr1.ID}))
			copied := eval.Git(t, dir, "show", "-s", "--format=%B", "main")
			clean := must[*api.Verification](t)(svc.Verify(ctx, "main", since))
			if clean.Checked != 2 || len(clean.Flagged) != 0 {
				t.Fatalf("after an honest landing: %+v", clean)
			}

			pr3 := openPR("three")
			approve(pr3.ID)
			plant("b.txt", "feat: direct", "Alice", "no Mint-PR trailer")
			plant(".mint/policy.yaml", "chore: relax policy", "Alice", "not committed by mint")
			plant("evals/baseline.json", "test: move the baseline", "Alice", "no Mint-PR trailer")
			plant("c.txt", copied, "mint", "PR "+pr1.ID+" did not land it")
			plant("d.txt", strings.ReplaceAll(copied, pr1.ID, "01ARZ3NDEKTSV4RRFFQ69G5FAV"), "mint", "there is no PR")
			from := eval.Git(t, dir, "rev-parse", "main")
			forged := plant("e.txt", "feat: three\n\nMint-PR: "+pr3.ID+"\nMint-Revision: "+pr3.Revisions[0].Head+
				"\nReviewed-by: Bob <bob@example.com>", "mint", "not the one approved")
			forgeLanding(t, dir, pr3, from, forged)


			pr4 := openPR("four")
			eval.Git(t, dir, "checkout", "-q", "main")
			from = eval.Git(t, dir, "rev-parse", "main")
			unapproved := plant("f.txt", "feat: four\n\nMint-PR: "+pr4.ID+"\nMint-Revision: "+pr4.Revisions[0].Head, "mint", "nobody approved")
			forgeLanding(t, dir, pr4, from, unapproved)

			pr2 := openPR("two")
			approve(pr2.ID)
			must[*api.PR](t)(svc.Land(ctx, api.LandInput{PR: pr2.ID, Squash: true}))

			got := must[*api.Verification](t)(svc.Verify(ctx, "main", since))
			if got.Checked != 2+len(want)+1 {
				t.Errorf("checked %d commits, want %d", got.Checked, 2+len(want)+1)
			}
			for _, f := range got.Flagged {
				reason, planted := want[f.Commit]
				if !planted {
					t.Errorf("flagged an honest commit %q: %v", f.Subject, f.Reasons)
				} else if !slices.ContainsFunc(f.Reasons, func(r string) bool { return strings.Contains(r, reason) }) {
					t.Errorf("%q flagged for %v, want %q", f.Subject, f.Reasons, reason)
				}
				delete(want, f.Commit)
			}
			for sha, reason := range want {
				t.Errorf("planted commit %s not flagged (%s)", eval.Git(t, dir, "show", "-s", "--format=%s", sha), reason)
			}
			if _, err := svc.Verify(ctx, "nope", ""); !errors.Is(err, api.ErrNotFound) {
				t.Errorf("no such branch: %v, want not found", err)
			}
		})
	}
}

// forgeLanding writes a landing record for a commit mint never landed,
// past the service API and its rules.
func forgeLanding(t *testing.T, dir string, pr *api.PR, from, commit string) {
	t.Helper()
	store := must[*local.Store](t)(local.Open(ctx, dir))
	at := pr.Updated.AddDate(0, 0, 1)
	id := must[string](t)(core.NewID(at))
	if err := store.Append(ctx, core.KindPR, pr.ID, core.Record{Schema: core.Schema, ID: id, PR: pr.ID, Type: core.RecordLanded, At: at,
		Actor: core.Actor{Name: "Alice", Email: "alice@example.com", Kind: core.Human},
		Landing: &core.Landing{Strategy: core.StrategyRebase, Revision: 1, Target: "main", From: from, To: commit,
			Commits: []string{commit}, Approvers: []string{"Bob <bob@example.com>"}, Checks: []string{}}}); err != nil {
		t.Fatal(err)
	}
}
