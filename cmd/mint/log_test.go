package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestMain sends the logs of every test run to mint.test.log (R-CLI-10).
func TestMain(m *testing.M) {
	os.Exit(eval.RunLogged(m, testLogFile))
}

// logLines decodes JSON log lines.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		lines = append(lines, m)
	}
	return lines
}

// mintLogged runs the CLI with a logger at level that writes to logs.
func mintLogged(t *testing.T, level, dir string, args ...string) (*bytes.Buffer, int) {
	t.Helper()
	var logs, out, errb bytes.Buffer
	log, err := newLogger(level, &logs)
	if err != nil {
		t.Fatal(err)
	}
	code := run(log.WithContext(context.Background()), append(args, "-C", dir), strings.NewReader(""), &out, &errb)
	return &logs, code
}

func TestCommandsAreLogged(t *testing.T) {
	eval.Rule(t, "E-CLI-06")
	dir := eval.Repo(t, "Alice")

	logs, code := mintLogged(t, "info", dir, "init")
	if code != 0 {
		t.Fatalf("init: exit %d", code)
	}
	lines := logLines(t, logs)
	if len(lines) < 2 {
		t.Fatalf("want a start and a finish line, got %v", lines)
	}
	first, last := lines[0], lines[len(lines)-1]
	if first["message"] != "command started" || first["command"] != "init" || first["level"] != "info" {
		t.Errorf("first line: %v", first)
	}
	if last["message"] != "command finished" || last["command"] != "init" || last["exit"] != float64(0) {
		t.Errorf("last line: %v", last)
	}
	if _, ok := last["duration"]; !ok {
		t.Errorf("finish line has no duration: %v", last)
	}

	logs, code = mintLogged(t, "info", dir, "label", "ZZZZZZZZ", "factory")
	if code == 0 {
		t.Fatal("labelling a missing issue succeeded")
	}
	lines = logLines(t, logs)
	last = lines[len(lines)-1]
	if last["message"] != "command failed" || last["level"] != "warn" || last["exit"] != float64(code) || last["error"] == nil {
		t.Errorf("failure line: %v", last)
	}

	if logs, _ := mintLogged(t, "", dir, "status"); !strings.Contains(logs.String(), `"command finished"`) {
		t.Errorf("MINT_LOG unset did not log at info: %s", logs)
	}
	if logs, _ := mintLogged(t, "off", dir, "status"); logs.Len() != 0 {
		t.Errorf("MINT_LOG=off logged: %s", logs)
	}
	if logs, _ := mintLogged(t, "error", dir, "status"); logs.Len() != 0 {
		t.Errorf("MINT_LOG=error logged a successful run: %s", logs)
	}
}

func TestLogLevels(t *testing.T) {
	eval.Rule(t, "E-CLI-06")
	for _, level := range []string{"", "off", "debug", "info", "warn", "error", "INFO"} {
		if _, err := newLogger(level, &bytes.Buffer{}); err != nil {
			t.Errorf("MINT_LOG=%q: %v", level, err)
		}
	}
	_, err := newLogger("loud", &bytes.Buffer{})
	if err == nil {
		t.Fatal("MINT_LOG=loud was accepted")
	}
	for _, want := range []string{"MINT_LOG", "loud", "debug, info, warn, error or off"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestLogFileIsAppendedAndCreated(t *testing.T) {
	eval.Rule(t, "E-CLI-06")
	if logFile != "mint.log" || testLogFile != "mint.test.log" {
		t.Fatalf("log files are %q and %q, want mint.log and mint.test.log", logFile, testLogFile)
	}
	path := filepath.Join(t.TempDir(), "mint.log")
	for _, line := range []string{"one\n", "two\n"} {
		f, err := openLog(path)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(line)
		f.Close()
	}
	if b, _ := os.ReadFile(path); string(b) != "one\ntwo\n" {
		t.Fatalf("log file holds %q, want both lines appended", b)
	}
}

func TestTestsLogToTestLogFile(t *testing.T) {
	eval.Rule(t, "E-CLI-06")
	before := fileSize(t, testLogFile)
	dir := eval.Repo(t, "Alice")
	if _, errOut, code := mint(t, dir, "init"); code != 0 {
		t.Fatalf("init: %s", errOut)
	}
	if fileSize(t, testLogFile) <= before {
		t.Fatalf("running a command in a test did not append to %s", testLogFile)
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// messages returns the log messages at info level and above, in order.
func messages(t *testing.T, logs *bytes.Buffer) []string {
	t.Helper()
	var out []string
	for _, l := range logLines(t, logs) {
		out = append(out, l["message"].(string))
	}
	return out
}

func TestStepsAreLogged(t *testing.T) {
	eval.Rule(t, "E-CLI-06")
	dir := eval.Repo(t, "Alice")
	steps := map[string][]string{
		"init":   {"layout read", "layout step committed", "log files ignored", "refspecs configured"},
		"add":    {"config loaded", "backend opened", "record appended"},
		"label":  {"config loaded", "backend opened", "labels listed"},
		"status": {"config loaded", "backend opened", "status counted"},
	}
	for _, args := range [][]string{{"init"}, {"add", "feat: one"}, {"label"}, {"status"}} {
		logs, code := mintLogged(t, "info", dir, args...)
		if code != 0 {
			t.Fatalf("mint %v: exit %d", args, code)
		}
		got := messages(t, logs)
		want := append(append([]string{"command started"}, steps[args[0]]...), "command finished")
		if !slices.Equal(got, want) {
			t.Errorf("mint %v logged %q, want %q", args, got, want)
		}
	}

	logs, _ := mintLogged(t, "info", dir, "add", "feat: two")
	for _, l := range logLines(t, logs) {
		if l["message"] == "record appended" && (l["kind"] != "issue" || l["type"] != "issue.opened" || l["id"] == nil) {
			t.Errorf("record line lacks kind, type or id: %v", l)
		}
	}
}
