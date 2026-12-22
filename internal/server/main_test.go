package server

import (
	"os"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMain sends the logs of every test run to mint.test.log (R-CLI-10).
func TestMain(m *testing.M) {
	os.Exit(eval.RunLogged(m, api.TestLogFile))
}
