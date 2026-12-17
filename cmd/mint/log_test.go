package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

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

	if logs, _ := mintLogged(t, "", dir, "status"); logs.Len() != 0 {
		t.Errorf("MINT_LOG unset logged: %s", logs)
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
