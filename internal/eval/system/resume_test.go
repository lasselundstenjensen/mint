package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/backend/local"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// mortal is a local backend that dies just before its nth write: that
// write and all later ones fail, and the run is cancelled, as if mint had
// been killed there.
type mortal struct {
	*local.Store
	writes, diesAt int
	die            func()
}

var errKilled = errors.New("killed")

func (m *mortal) write(do func() error) error {
	if m.writes++; m.writes >= m.diesAt {
		m.die()
		return errKilled
	}
	return do()
}

func (m *mortal) Append(ctx context.Context, kind core.Kind, id string, recs ...core.Record) error {
	return m.write(func() error { return m.Store.Append(ctx, kind, id, recs...) })
}

func (m *mortal) UpdateBranch(ctx context.Context, branch, new, old string) error {
	return m.write(func() error { return m.Store.UpdateBranch(ctx, branch, new, old) })
}

// TestRunResumes kills a run before each of its writes in turn. The next
// run always finishes the work: one PR for the issue, landed, the issue
// closed, and nothing on main that bypassed review (R-FAC-03).
//
//	author: branch ─ PR ─ link   review   fix: branch ─ revision   review   land: main ─ record ─ close
//	        ✗        ✗    ✗      ✗             ✗        ✗          ✗              ✗      ✗        ✗
func TestRunResumes(t *testing.T) {
	t.Parallel()
	eval.Backends(t, "E-FAC-03")
	const writes = 10 // in a run without a kill
	for diesAt := 1; diesAt <= writes+1; diesAt++ {
		t.Run(fmt.Sprintf("before write %d", diesAt), func(t *testing.T) {
			t.Parallel()
			dir, svc, ids := runFixture(t, true, "feat: rough")
			issue := ids["feat: rough"]
			since := eval.Git(t, dir, "rev-parse", "main")

			killed, die := context.WithCancel(ctx)
			defer die()
			store := &mortal{Store: must[*local.Store](t)(local.Open(ctx, dir)), diesAt: diesAt, die: die}
			if _, err := api.New(store, store).Run(killed, nil, &scripted{t: t}); (err == nil) != (diesAt > writes) {
				t.Fatalf("after %d writes: %v; is the number of writes still %d?", store.writes, err, writes)
			}
			if diesAt <= writes {
				after := must[[]api.RunResult](t)(svc.Run(ctx, nil, &scripted{t: t}))
				if len(after) != 1 || after[0].Outcome != "done" {
					t.Fatalf("the next run: %+v", after)
				}
			}
			prs := must[[]api.PRSummary](t)(svc.ListPRs(ctx, ""))
			is := must[*api.Issue](t)(svc.GetIssue(ctx, issue))
			if len(prs) != 1 || prs[0].State != "merged" || is.State != "closed" || strings.Join(is.Links, " ") != prs[0].ID {
				t.Errorf("issue %s linked to %v, PRs %+v", is.State, is.Links, prs)
			}
			if v := must[*api.Verification](t)(svc.Verify(ctx, "main", since)); v.Checked != 2 || len(v.Flagged) != 0 {
				t.Errorf("main holds %+v", v)
			}
		})
	}
}
