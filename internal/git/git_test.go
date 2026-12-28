package git

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// TestCommandsAreLogged: at level debug, mint's log shows each git command
// and why it failed; at info it shows none (R-CLI-10).
//
//	git --version       →   command, duration
//	git no-such-thing   →   command, duration, what git said
func TestCommandsAreLogged(t *testing.T) {
	var log bytes.Buffer
	g := &Git{Dir: t.TempDir()}
	run := func(level zerolog.Level, args ...string) string {
		log.Reset()
		g.Run(zerolog.New(&log).Level(level).WithContext(context.Background()), "secret input", args...)
		return log.String()
	}
	if got := run(zerolog.DebugLevel, "--version"); !strings.Contains(got, `"args":["--version"]`) || !strings.Contains(got, `"duration"`) || strings.Contains(got, `"error"`) {
		t.Errorf("a command that works: %s", got)
	}
	if got := run(zerolog.DebugLevel, "no-such-thing"); !strings.Contains(got, "is not a git command") || strings.Contains(got, "secret input") {
		t.Errorf("a command that fails: %s", got)
	}
	if got := run(zerolog.InfoLevel, "--version"); got != "" {
		t.Errorf("at info: %s", got)
	}
}
