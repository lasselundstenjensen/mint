// Command mint is the CLI front-end. It holds no domain logic: it talks to
// the service API (R-ARCH-03) and starts the local server for mint review.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/rs/zerolog"
)

const usage = `mint: a software factory anchored in git

Usage:
  mint init      set up or migrate .mint/ and the refs/mint/* refspecs
  mint add       add an issue: mint add "TITLE" [-f FILE] (body from FILE or stdin)
  mint label     list open issues and label options; mint label ID LABEL [--remove]
  mint run       run the factory on issues labelled factory, or on named ones: mint run [ID...]
  mint status    show counts of issues and PRs
  mint review    open the review UI

Flags (after the command): --json, -C DIR
`

// Commands is the v1 command set (R-CLI-01). Everything else is service API.
var Commands = []string{"init", "add", "label", "run", "status", "review"}

func main() {
	var w io.Writer = io.Discard
	f, err := openLog(logFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mint: this run is not logged: %v: check that the directory is writable\n", err)
	} else {
		w = f
	}
	log, err := newLogger(os.Getenv("MINT_LOG"), w)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mint:", err)
		os.Exit(2)
	}
	code := run(log.WithContext(context.Background()), os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if f != nil {
		f.Close()
	}
	os.Exit(code)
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

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	log := zerolog.Ctx(ctx).With().Str("command", args[0]).Logger()
	log.Info().Strs("args", args[1:]).Msg("command started")
	start := time.Now()
	var c common
	err := dispatch(log.WithContext(ctx), args, &c, stdin, stdout)
	code := exitCode(err)
	if err == nil {
		log.Info().Int("exit", code).Dur("duration", time.Since(start)).Msg("command finished")
		return code
	}
	log.Warn().Err(err).Int("exit", code).Dur("duration", time.Since(start)).Msg("command failed")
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
		}
		json.NewEncoder(stderr).Encode(map[string]string{"error": err.Error(), "kind": kind})
	} else {
		fmt.Fprintln(stderr, "mint:", err)
	}
	return code
}

// exitCode is 0 on success, 2 for usage errors and 1 for other failures.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp), errors.Is(err, errUsage):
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

func dispatch(ctx context.Context, args []string, c *common, stdin io.Reader, out io.Writer) error {
	cmd, rest := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	c.register(fs)
	var file string
	var remove bool
	switch cmd {
	case "add":
		fs.StringVar(&file, "f", "", "read the issue body from this file")
	case "label":
		fs.BoolVar(&remove, "remove", false, "remove the label instead of adding it")
	}
	pos, err := parse(fs, rest)
	if err != nil {
		return err
	}

	if cmd == "init" {
		if len(pos) > 0 {
			return usageErr("mint init takes no arguments")
		}
		res, err := api.Init(ctx, c.dir)
		if err != nil {
			return err
		}
		return emit(out, c, res, func(w io.Writer) { printInit(w, res) })
	}
	if !slices.Contains(Commands, cmd) {
		return usageErr("unknown command %q: use one of %s", cmd, strings.Join(Commands, ", "))
	}
	// Every command checks the layout and config first (R-NF-05).
	svc, err := api.Open(ctx, c.dir)
	if err != nil {
		return err
	}

	switch cmd {
	case "add":
		if len(pos) != 1 {
			return usageErr(`mint add needs one title: mint add "TITLE" [-f FILE]`)
		}
		body, err := readBody(file, stdin)
		if err != nil {
			return err
		}
		is, err := svc.AddIssue(ctx, api.AddIssueInput{Title: pos[0], Body: body})
		if err != nil {
			return err
		}
		return emit(out, c, is, func(w io.Writer) {
			fmt.Fprintf(w, "Added issue %s: %s\nLabel it for the factory with: mint label %s factory\n",
				api.ShortID(is.ID), is.Title, api.ShortID(is.ID))
		})

	case "label":
		switch len(pos) {
		case 0:
			if remove {
				return usageErr("--remove needs an issue and a label: mint label ID LABEL --remove")
			}
			v, err := svc.LabelView(ctx)
			if err != nil {
				return err
			}
			return emit(out, c, v, func(w io.Writer) { printLabels(w, v) })
		case 2:
			is, err := svc.SetLabel(ctx, pos[0], pos[1], !remove, "")
			if err != nil {
				return err
			}
			verb := "Added"
			if remove {
				verb = "Removed"
			}
			return emit(out, c, is, func(w io.Writer) {
				fmt.Fprintf(w, "%s label %s on issue %s. Labels now: %s\n", verb, pos[1], api.ShortID(is.ID), labelList(is.Labels))
			})
		}
		return usageErr("mint label takes no arguments, or an issue and a label: mint label ID LABEL [--remove]")

	case "run":
		return runFactory(ctx, svc, c, pos, out)

	case "status":
		if len(pos) > 0 {
			return usageErr("mint status takes no arguments")
		}
		st, err := svc.Status(ctx)
		if err != nil {
			return err
		}
		return emit(out, c, st, func(w io.Writer) { printStatus(w, st) })

	case "review":
		if len(pos) > 0 {
			return usageErr("mint review takes no arguments")
		}
		return review(ctx, svc, c, out)
	}
	return fmt.Errorf("mint %s is in the command list but does nothing: use another command", cmd)
}

// readBody reads an issue body from file, or from stdin when no file is
// given and stdin is not a terminal.
func readBody(file string, stdin io.Reader) (string, error) {
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("cannot read the issue body: %v: check the path given with -f", err)
		}
		return string(b), nil
	}
	if f, ok := stdin.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			return "", nil // a terminal: no body
		}
	}
	if stdin == nil {
		return "", nil
	}
	b, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read the issue body from stdin: %v: use -f FILE instead", err)
	}
	return string(b), nil
}

func labelList(labels []string) string {
	if len(labels) == 0 {
		return "(none)"
	}
	return strings.Join(labels, ", ")
}

func printLabels(w io.Writer, v *api.LabelView) {
	if len(v.Issues) == 0 {
		fmt.Fprintln(w, "No open issues. Add one with: mint add \"TITLE\"")
	} else {
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ISSUE\tLABELS\tTITLE")
		for _, is := range v.Issues {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", api.ShortID(is.ID), labelList(is.Labels), is.Title)
		}
		tw.Flush()
	}
	fmt.Fprintln(w, "\nLabel options (.mint/labels.yaml):")
	for _, o := range v.Options {
		fmt.Fprintf(w, "  %-12s %s\n", o.Name, o.Description)
	}
}

func printStatus(w io.Writer, st *api.Status) {
	fmt.Fprintf(w, "Issues: %d open, %d in progress, %d done\n", st.Issues.Open, st.Issues.InProgress, st.Issues.Done)
	fmt.Fprintf(w, "PRs:    %d open, %d awaiting human review, %d merged\n", st.PRs.Open, st.PRs.AwaitingHumanReview, st.PRs.Merged)
	if !st.Factory.Running {
		fmt.Fprintln(w, "Factory: idle")
		return
	}
	if len(st.Factory.Issues) == 0 {
		fmt.Fprintln(w, "Factory: running")
		return
	}
	var short []string
	for _, id := range st.Factory.Issues {
		short = append(short, api.ShortID(id))
	}
	fmt.Fprintf(w, "Factory: working on %s\n", strings.Join(short, ", "))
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
