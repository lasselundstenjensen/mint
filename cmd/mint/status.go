package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// syncWait is the longest mint status waits for the remote (ADR 0009).
const syncWait = 3 * time.Second

// statusReport is what mint status shows: the counts, and how up to date
// they are.
type statusReport struct {
	*api.Status
	Sync api.SyncState `json:"sync"`
}

// status syncs records first, so that the counts include what others did,
// then counts. Without the remote it counts what is here.
func status(ctx context.Context, svc *api.Service) (*statusReport, error) {
	syncing, cancel := context.WithTimeout(ctx, syncWait)
	defer cancel()
	sync := svc.AutoSync(syncing)
	counts, err := svc.Status(ctx)
	if err != nil {
		return nil, err
	}
	return &statusReport{Status: counts, Sync: sync}, nil
}

func printStatus(w io.Writer, st *statusReport) {
	fmt.Fprintf(w, "Issues: %d open, %d in progress, %d done\n", st.Issues.Open, st.Issues.InProgress, st.Issues.Done)
	fmt.Fprintf(w, "PRs:    %d open, %d awaiting human review, %d merged\n", st.PRs.Open, st.PRs.AwaitingHumanReview, st.PRs.Merged)
	fmt.Fprintf(w, "Factory: %s\n", factoryText(st.Factory))
	printSync(w, st.Sync)
}

func factoryText(f api.Factory) string {
	if !f.Running {
		return "idle"
	}
	if len(f.Issues) == 0 {
		return "running"
	}
	var short []string
	for _, id := range f.Issues {
		short = append(short, api.ShortID(id))
	}
	return "working on " + strings.Join(short, ", ")
}

// printSync says when records were last shared with other clones, and what
// went wrong if they were not just now.
func printSync(w io.Writer, s api.SyncState) {
	if s.Remote == "" && s.Problem == "" {
		fmt.Fprintln(w, "Synced: never, there is no remote to sync with")
		return
	}
	last := "never"
	if s.LastSuccess != nil {
		last = s.LastSuccess.Local().Format("2 Jan 2006 15:04")
	}
	fmt.Fprintf(w, "Synced: %s\n", last)
	if s.Problem != "" {
		problem, _, _ := strings.Cut(s.Problem, "\n")
		fmt.Fprintf(w, "Sync problem: %s\n", problem)
	}
}
