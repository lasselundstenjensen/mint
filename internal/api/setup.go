package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/lasselundstenjensen/mint/internal/backend/local"
	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/workspace"
	"github.com/rs/zerolog"
)

// ErrConfig marks errors about the content of `.mint/` or its layout.
var ErrConfig = config.ErrConfig

// Open returns a service for the repository at dir. It checks the `.mint/`
// layout and config before anything else (R-NF-05, R-MODE-06) and picks the
// backend named in `.mint/config.yaml` (R-MODE-02).
func Open(ctx context.Context, dir string) (*Service, error) {
	ws, err := workspace.Open(ctx, dir)
	if err != nil {
		return nil, err
	}
	files, err := ws.Read()
	if err != nil {
		return nil, err
	}
	set, err := config.Parse(files)
	if err != nil {
		return nil, layoutErr(err)
	}
	for _, a := range set.Agents.Agents {
		if _, err := core.NewAgent(a.Name); err != nil {
			return nil, fmt.Errorf("%w: %s/%s: %w", ErrConfig, config.Dir, config.AgentsFile, err)
		}
	}
	log := zerolog.Ctx(ctx)
	log.Info().Int("layout", set.Config.Layout).Str("backend", set.Config.Backend).Msg("config loaded")
	switch set.Config.Backend {
	case "local":
		st, err := local.Open(ctx, ws.Root)
		if err != nil {
			return nil, err
		}
		log.Info().Str("backend", "local").Str("root", ws.Root).Msg("backend opened")
		s := New(st, st)
		s.config = set
		return s, nil
	}
	return nil, fmt.Errorf("%w: backend %q is not built yet: set backend: local in %s/%s",
		ErrConfig, set.Config.Backend, config.Dir, config.ConfigFile)
}

// layoutErr marks layout errors as config errors for callers that only
// tell rule, config and other errors apart.
func layoutErr(err error) error {
	if errors.Is(err, config.ErrNotSetUp) || errors.Is(err, config.ErrTooNew) || errors.Is(err, config.ErrTooOld) {
		return fmt.Errorf("%w: %w", ErrConfig, err)
	}
	return err
}

// LogFile and TestLogFile name the files mint logs to (R-CLI-10).
const (
	LogFile     = config.LogFile
	TestLogFile = config.TestLogFile
)

// Init sets up mint in the repository at dir (R-CLI-05). With no `.mint/`
// it writes the default files; on an older layout it migrates one layout at
// a time, one Conventional Commit per step (R-NF-06). It then configures the
// `refs/mint/*` refspecs. Running it again on a current layout changes
// nothing.
func Init(ctx context.Context, dir string) (*InitResult, error) {
	return initWith(ctx, dir, config.DefaultMigrator())
}

func initWith(ctx context.Context, dir string, m config.Migrator) (*InitResult, error) {
	ws, err := workspace.Open(ctx, dir)
	if err != nil {
		return nil, err
	}
	files, err := ws.Read()
	if err != nil {
		return nil, err
	}
	from, err := config.LayoutOf(files)
	if err != nil {
		return nil, err
	}
	log := zerolog.Ctx(ctx)
	log.Info().Int("layout", from).Int("current", config.Layout).Msg("layout read")
	res := &InitResult{From: from, Layout: from, Commits: []Commit{}, Remotes: []string{}}
	unignored, err := ws.MissingIgnores(ctx, config.LogFiles)
	if err != nil {
		return nil, err
	}
	if from == 0 && len(files) > 0 {
		return nil, fmt.Errorf("%w: %s/ has files but no %s: move them away or restore %s from git, then run mint init again",
			ErrConfig, config.Dir, config.ConfigFile, config.ConfigFile)
	}

	type change struct {
		layout int
		msg    string
		apply  func(config.Files) (config.Files, error)
	}
	var changes []change
	start := from
	if from == 0 {
		start = config.Layout
		changes = append(changes, change{config.Layout,
			fmt.Sprintf("chore(mint): set up mint with layout %d\n\nCreated by mint init.\n", config.Layout),
			func(config.Files) (config.Files, error) { return config.Defaults(), nil }})
	}
	steps, err := m.Plan(start)
	if err != nil {
		return nil, err
	}
	for _, s := range steps {
		changes = append(changes, change{s.From + 1,
			fmt.Sprintf("chore(mint): migrate .mint to layout %d\n\n%s\n\nCreated by mint init.\n", s.From+1, s.Title),
			s.Apply})
	}
	if len(changes) > 0 {
		if err := ws.Clean(ctx); err != nil {
			return nil, err
		}
	}
	for _, c := range changes {
		next, err := c.apply(files.Clone())
		if err == nil {
			err = checkStep(next, c.layout)
		}
		if err != nil {
			return res, fmt.Errorf("migrating to layout %d failed, nothing was changed for this step: %w", c.layout, err)
		}
		sha, err := commitStep(ctx, ws, files, next, c.msg)
		if err != nil {
			return res, fmt.Errorf("migrating to layout %d failed, nothing was changed for this step: %w", c.layout, err)
		}
		files = next
		res.Layout = c.layout
		res.Commits = append(res.Commits, Commit{SHA: sha, Message: c.msg})
		log.Info().Int("layout", c.layout).Str("commit", sha).Msg("layout step committed")
	}

	if len(unignored) > 0 {
		msg := "chore(mint): ignore mint log files\n\nCreated by mint init.\n"
		sha, err := ws.Ignore(ctx, "mint log files (R-CLI-10)", unignored, msg)
		if err != nil {
			return res, fmt.Errorf("adding mint's log files to .gitignore failed: %w", err)
		}
		res.Commits = append(res.Commits, Commit{SHA: sha, Message: msg})
		log.Info().Strs("files", unignored).Str("commit", sha).Msg("log files ignored")
	}

	backend := "local"
	if m.Layout == config.Layout { // a test migrator may target a layout this build cannot parse
		set, err := config.Parse(files)
		if err != nil {
			return res, err
		}
		backend = set.Config.Backend
	}
	if backend == "local" {
		st, err := local.Open(ctx, ws.Root)
		if err != nil {
			return res, err
		}
		remotes, err := st.Init(ctx)
		if err != nil {
			return res, err
		}
		res.Remotes = append(res.Remotes, remotes...)
		log.Info().Strs("remotes", remotes).Msg("refspecs configured")
	}
	return res, nil
}

// checkStep makes sure a step produced the layout it promised.
func checkStep(next config.Files, want int) error {
	got, err := config.LayoutOf(next)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("step wrote layout %d, want %d: this is a bug in mint, please report it", got, want)
	}
	return nil
}

// commitStep writes and commits one step, or restores `.mint/` to prev.
func commitStep(ctx context.Context, ws *workspace.Workspace, prev, next config.Files, msg string) (string, error) {
	err := ws.Write(prev, next)
	var sha string
	if err == nil {
		sha, err = ws.Commit(ctx, msg)
	}
	if err != nil {
		if rerr := ws.Write(next, prev); rerr != nil {
			return "", fmt.Errorf("%w; restoring %s/ also failed: %v", err, config.Dir, rerr)
		}
		if rerr := ws.Unstage(ctx); rerr != nil {
			return "", fmt.Errorf("%w; unstaging %s/ also failed: %v", err, config.Dir, rerr)
		}
		return "", err
	}
	return sha, nil
}
