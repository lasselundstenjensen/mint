package eval

import (
	"fmt"
	"os"
	"testing"

	"github.com/rs/zerolog"
)

// RunLogged runs the tests with every log line of the code under test
// appended to the file at path, created if missing (R-CLI-10). Code that
// logs through zerolog.Ctx with no logger in its context uses this one.
// Call it from TestMain and pass its result to os.Exit.
func RunLogged(m *testing.M, path string) int {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer f.Close()
	log := zerolog.New(f).Level(zerolog.DebugLevel).With().Timestamp().Logger()
	zerolog.DefaultContextLogger = &log
	return m.Run()
}
