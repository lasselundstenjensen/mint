// Command mint is the CLI front-end. It holds no domain logic and talks only
// to the service API (R-ARCH-03).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/lasselundstenjensen/mint/internal/api"
)

const usage = `mint: git-native pull requests and reviews

Usage:
  mint init                         configure remotes to fetch and push refs/mint/*
  mint pr open -t TITLE [-m BODY] [--source BRANCH] [--target BRANCH] [--draft]
  mint pr list [--state STATE]
  mint pr show ID
  mint pr update ID                 record the source branch's new head as a revision
  mint review ID --approve | --request-changes | --comment | --escalate [-m BODY]

Global flags (after the subcommand): --json, -C DIR, --agent NAME
`

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// common holds flags every command accepts.
type common struct {
	json  bool
	dir   string
	agent string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.BoolVar(&c.json, "json", false, "print JSON for scripts and agents")
	fs.StringVar(&c.dir, "C", ".", "run as if started in this directory")
	fs.StringVar(&c.agent, "agent", "", "act as the named agent")
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	var c common
	err := dispatch(ctx, args, &c, stdout)
	if err == nil {
		return 0
	}
	if c.json {
		kind := "error"
		switch {
		case errors.Is(err, api.ErrRule):
			kind = "rule"
		case errors.Is(err, api.ErrNotFound):
			kind = "not_found"
		}
		json.NewEncoder(stderr).Encode(map[string]string{"error": err.Error(), "kind": kind})
	} else {
		fmt.Fprintln(stderr, "mint:", err)
	}
	if errors.Is(err, flag.ErrHelp) || errors.Is(err, errUsage) {
		return 2
	}
	return 1
}

var errUsage = errors.New("usage")

func usageErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s (see mint --help)", errUsage, fmt.Sprintf(format, a...))
}

// parse parses flags that may come before or after positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageErr("%v", err)
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func dispatch(ctx context.Context, args []string, c *common, out io.Writer) error {
	cmd, rest := args[0], args[1:]
	if cmd == "pr" {
		if len(rest) == 0 {
			return usageErr("mint pr needs a subcommand: open, list, show or update")
		}
		cmd, rest = "pr "+rest[0], rest[1:]
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	c.register(fs)

	switch cmd {
	case "init":
		if _, err := parse(fs, rest); err != nil {
			return err
		}
		remotes, err := api.Init(ctx, c.dir)
		if err != nil {
			return err
		}
		return emit(out, c, remotes, func(w io.Writer) {
			if len(remotes) == 0 {
				fmt.Fprintln(w, "No remotes to configure; mint records stay local until you add one and run mint init again.")
				return
			}
			fmt.Fprintf(w, "Configured %s to fetch and push refs/mint/*.\n", strings.Join(remotes, ", "))
		})

	case "pr open":
		var in api.OpenPRInput
		fs.StringVar(&in.Title, "t", "", "title")
		fs.StringVar(&in.Description, "m", "", "description")
		fs.StringVar(&in.SourceBranch, "source", "", "source branch (default: current branch)")
		fs.StringVar(&in.TargetBranch, "target", "main", "target branch")
		fs.BoolVar(&in.Draft, "draft", false, "open as a draft")
		if _, err := parse(fs, rest); err != nil {
			return err
		}
		if in.Title == "" {
			return usageErr("mint pr open needs a title: -t TITLE")
		}
		in.AgentName = c.agent
		svc, err := api.OpenLocal(ctx, c.dir)
		if err != nil {
			return err
		}
		pr, err := svc.OpenPR(ctx, in)
		if err != nil {
			return err
		}
		return emit(out, c, pr, func(w io.Writer) {
			fmt.Fprintf(w, "Opened PR %s: %s (%s -> %s)\n", api.ShortID(pr.ID), pr.Title, pr.SourceBranch, pr.TargetBranch)
		})

	case "pr list":
		var state string
		fs.StringVar(&state, "state", "", "only PRs in this state")
		if _, err := parse(fs, rest); err != nil {
			return err
		}
		svc, err := api.OpenLocal(ctx, c.dir)
		if err != nil {
			return err
		}
		prs, err := svc.ListPRs(ctx, state)
		if err != nil {
			return err
		}
		return emit(out, c, prs, func(w io.Writer) {
			if len(prs) == 0 {
				fmt.Fprintln(w, "No PRs. Open one with mint pr open -t TITLE.")
				return
			}
			tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tSTATE\tREV\tBRANCHES\tAUTHOR\tTITLE")
			for _, p := range prs {
				fmt.Fprintf(tw, "%s\t%s\t%d\t%s -> %s\t%s\t%s\n", api.ShortID(p.ID), p.State, p.Revision,
					p.SourceBranch, p.TargetBranch, p.Author.Name, p.Title)
			}
			tw.Flush()
		})

	case "pr show", "pr update":
		pos, err := parse(fs, rest)
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return usageErr("%s needs one PR id", cmd)
		}
		svc, err := api.OpenLocal(ctx, c.dir)
		if err != nil {
			return err
		}
		var pr *api.PR
		if cmd == "pr show" {
			pr, err = svc.GetPR(ctx, pos[0])
		} else {
			pr, err = svc.UpdatePR(ctx, pos[0], c.agent)
		}
		if err != nil {
			return err
		}
		return emit(out, c, pr, func(w io.Writer) { printPR(w, pr) })

	case "review":
		var approve, changes, comment, escalate bool
		var body string
		fs.BoolVar(&approve, "approve", false, "approve the current revision")
		fs.BoolVar(&changes, "request-changes", false, "request changes")
		fs.BoolVar(&comment, "comment", false, "comment without a verdict")
		fs.BoolVar(&escalate, "escalate", false, "ask a human expert to decide")
		fs.StringVar(&body, "m", "", "review body")
		pos, err := parse(fs, rest)
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return usageErr("mint review needs one PR id")
		}
		verdicts := map[string]bool{"approve": approve, "request-changes": changes, "comment": comment, "escalate": escalate}
		var verdict string
		for v, set := range verdicts {
			if set {
				if verdict != "" {
					return usageErr("give exactly one of --approve, --request-changes, --comment, --escalate")
				}
				verdict = v
			}
		}
		if verdict == "" {
			return usageErr("give one of --approve, --request-changes, --comment, --escalate")
		}
		svc, err := api.OpenLocal(ctx, c.dir)
		if err != nil {
			return err
		}
		pr, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pos[0], Verdict: verdict, Body: body, AgentName: c.agent})
		if err != nil {
			return err
		}
		return emit(out, c, pr, func(w io.Writer) {
			fmt.Fprintf(w, "Recorded %s on revision %d of PR %s. PR is now %s.\n", verdict, pr.Revision, api.ShortID(pr.ID), pr.State)
		})
	}
	return usageErr("unknown command %q", cmd)
}

func emit(out io.Writer, c *common, v any, text func(io.Writer)) error {
	if c.json {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	text(out)
	return nil
}

func printPR(w io.Writer, p *api.PR) {
	fmt.Fprintf(w, "PR %s  [%s]\n%s\n", p.ID, p.State, p.Title)
	fmt.Fprintf(w, "%s -> %s, revision %d, by %s <%s>\n", p.SourceBranch, p.TargetBranch, p.Revision, p.Author.Name, p.Author.Email)
	if p.Description != "" {
		fmt.Fprintf(w, "\n%s\n", p.Description)
	}
	fmt.Fprintln(w, "\nTimeline:")
	for _, e := range p.Timeline {
		fmt.Fprintf(w, "  %s  %-20s %s\n", e.At.Format("2006-01-02 15:04"), e.Actor.Name, e.Summary)
	}
	for _, r := range p.Reviews {
		if r.Body == "" {
			continue
		}
		mark := ""
		if !r.Current {
			mark = " (outdated)"
		}
		fmt.Fprintf(w, "\n%s, %s on revision %d%s:\n  %s\n", r.Reviewer.Name, r.Verdict, r.Revision, mark,
			strings.ReplaceAll(r.Body, "\n", "\n  "))
	}
}
