package system

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// curious authors like scripted, but first looks around while the run is
// going on.
type curious struct {
	*scripted
	look func(issue string)
}

func (c curious) Author(ctx context.Context, task api.AgentTask) (string, string, error) {
	c.look(task.Issue.ID)
	return c.scripted.Author(ctx, task)
}

// TestOneRunAtATime: two runs at once could both open a PR for an issue.
//
//	run 1   ├─ works on the issue ───────────┤
//	run 2          ✗ refused                      ✓ after it
//	status  idle   working on the issue           idle
func TestOneRunAtATime(t *testing.T) {
	t.Parallel()
	for _, backend := range eval.Backends(t, "E-FAC-03") {
		_, svc, ids := runFixture(t, true, "feat: x")
		looked := false
		agents := curious{&scripted{t: t}, func(issue string) {
			looked = true
			if f := must[*api.Status](t)(svc.Status(ctx)).Factory; !f.Running || strings.Join(f.Issues, " ") != ids["feat: x"] {
				t.Errorf("%s: status during the run: %+v", backend, f)
			}
			if _, err := svc.Run(ctx, nil, &scripted{t: t}); !errors.Is(err, api.ErrRule) || !strings.Contains(err.Error(), api.ShortID(issue)) {
				t.Errorf("%s: a second run: %v, want refused, naming the issue", backend, err)
			}
		}}
		if r := must[[]api.RunResult](t)(svc.Run(ctx, nil, agents)); !looked || len(r) != 1 || r[0].Outcome != "done" {
			t.Errorf("%s: %+v", backend, r)
		}
		if f := must[*api.Status](t)(svc.Status(ctx)).Factory; f.Running || len(f.Issues) != 0 {
			t.Errorf("%s: status after the run: %+v", backend, f)
		}
		must[[]api.RunResult](t)(svc.Run(ctx, nil, agents))
	}
}
