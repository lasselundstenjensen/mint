package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// runOutput is what mint run --json prints.
type runOutput struct {
	Results []api.RunResult `json:"results"`
}

// runFactory works on the issues until each is done, waits for a human or
// failed, or until Ctrl-C (R-FAC-01 to R-FAC-03). It prints what finished
// even when it ends in an error.
func runFactory(ctx context.Context, svc *api.Service, c *common, issues []string, out io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	results, err := svc.Run(ctx, issues, noAgents{})
	if ctx.Err() != nil {
		err = errors.New("stopped before the run was finished: use mint run again to go on from here")
	}
	if results == nil {
		return err // refused before any work started
	}
	if emitErr := emit(out, c, runOutput{results}, func(w io.Writer) { printRun(w, results, err == nil) }); emitErr != nil {
		return emitErr
	}
	if err != nil {
		return err
	}
	failed := 0
	for _, r := range results {
		if r.Outcome == api.OutcomeFailed {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d issues failed: fix what is said about each, then use mint run again", failed, len(results))
	}
	return nil
}

func printRun(w io.Writer, results []api.RunResult, finished bool) {
	if len(results) == 0 && finished {
		fmt.Fprintln(w, "No open issues are labelled factory. Label one with: mint label ID factory")
	}
	for _, r := range results {
		fmt.Fprintf(w, "%s  %-7s  %s\n", api.ShortID(r.Issue), r.Outcome, r.Title)
		if r.Why != "" {
			fmt.Fprintf(w, "          %s\n", r.Why)
		}
	}
}

// noAgents stands in for the agents until they are built. A run can still
// land PRs that are approved.
type noAgents struct{}

func (noAgents) Author(context.Context, api.AgentTask) (string, string, error) {
	return "", "", noAgent("author", "M9")
}

func (noAgents) Review(context.Context, api.AgentTask) (api.ReviewInput, error) {
	return api.ReviewInput{}, noAgent("reviewer", "M8")
}

func (noAgents) Fix(context.Context, api.AgentTask) error {
	return noAgent("fixer", "M9")
}

func noAgent(name, milestone string) error {
	return fmt.Errorf("mint has no %s agent yet: it is planned for milestone %s (see docs/plan.md)", name, milestone)
}
