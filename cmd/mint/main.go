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

	"github.com/lasselundstenjensen/mint/internal/api"
)

const usage = `mint: a software factory anchored in git

Usage:
  mint init      set up or migrate .mint/ and the refs/mint/* refspecs
  mint add       add an issue
  mint label     list or change issue labels
  mint run       run the factory on issues
  mint status    show counts of issues and PRs
  mint review    open the review UI

Flags (after the command): --json, -C DIR
`

// Commands is the v1 command set (R-CLI-01). Everything else is service API.
var Commands = []string{"init", "add", "label", "run", "status", "review"}

// planned names the milestone that builds each command not built yet.
var planned = map[string]string{"add": "M2", "label": "M2", "status": "M2", "run": "M7", "review": "M6"}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// common holds flags every command accepts.
type common struct {
	json bool
	dir  string
}

func (c *common) register(fs *flag.FlagSet) {
	fs.BoolVar(&c.json, "json", false, "print JSON for scripts and agents")
	fs.StringVar(&c.dir, "C", ".", "run as if started in this directory")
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
		case errors.Is(err, api.ErrConfig):
			kind = "config"
		case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
			kind = "usage"
		case errors.Is(err, errNotBuilt):
			kind = "not_built"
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

var (
	errUsage    = errors.New("usage")
	errNotBuilt = errors.New("not built yet")
)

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
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	c.register(fs)
	// Every v1 command takes only the common flags so far.
	pos, err := parse(fs, rest)
	if err != nil {
		return err
	}

	switch cmd {
	case "init":
		if len(pos) > 0 {
			return usageErr("mint init takes no arguments")
		}
		res, err := api.Init(ctx, c.dir)
		if err != nil {
			return err
		}
		return emit(out, c, res, func(w io.Writer) { printInit(w, res) })

	case "add", "label", "run", "status", "review":
		// Every command checks the layout and config first (R-NF-05).
		if _, err := api.Open(ctx, c.dir); err != nil {
			return err
		}
		return fmt.Errorf("%w: mint %s is planned for milestone %s (see docs/plan.md); use a released mint that has it",
			errNotBuilt, cmd, planned[cmd])
	}
	return usageErr("unknown command %q: use one of %s", cmd, strings.Join(Commands, ", "))
}

func printInit(w io.Writer, res *api.InitResult) {
	switch {
	case res.From == 0:
		fmt.Fprintf(w, "Set up mint with layout %d in .mint/.\n", res.Layout)
	case res.From < res.Layout:
		fmt.Fprintf(w, "Migrated .mint/ from layout %d to %d.\n", res.From, res.Layout)
	default:
		fmt.Fprintf(w, ".mint/ is up to date (layout %d).\n", res.Layout)
	}
	for _, c := range res.Commits {
		subject, _, _ := strings.Cut(c.Message, "\n")
		fmt.Fprintf(w, "  %s %s\n", c.SHA[:12], subject)
	}
	if len(res.Remotes) == 0 {
		fmt.Fprintln(w, "No remotes to configure; mint records stay local until you add one and run mint init again.")
		return
	}
	fmt.Fprintf(w, "Configured %s to fetch and push refs/mint/*.\n", strings.Join(res.Remotes, ", "))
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
