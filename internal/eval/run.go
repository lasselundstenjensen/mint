package eval

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// CallsModel reports whether this test run starts agents with a real model
// (ADR 0013).
func CallsModel() bool { return os.Getenv("MINT_MODEL_EVALS") != "" }

// Run says what ran in one run of an agent, and what shows how it went.
type Run struct {
	Agent *Measured `json:"agent"` // nil if the run failed
	CLI   string    `json:"cli"`   // version of Claude Code
	// Transcript is the SHA-256 of the run's log. The log itself stays on
	// the machine that ran the agent, as it can hold private paths.
	Transcript string `json:"transcript"`
	// OutsideReads is how many times the agent named a file of the user
	// outside its own folder, whether or not it could read it.
	OutsideReads int `json:"outside_reads"`
}

// Log is the part of a run's log that evals use.
type Log struct {
	ID, CLI, Dir, Output, Error string
	Agent                       struct{ Version, Model string }
	Config                      string
	Answer                      json.RawMessage
}

// ReadRun reads the log of the only run in the repository dir. After a run
// with a real model it keeps the log as .git/mint/evals/<name>-<run>.json in
// this checkout, because dir goes away.
func ReadRun(t testing.TB, dir, name string) (Run, Log) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, ".git", "mint", "runs", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("%d logs of runs, want 1: %v", len(files), err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var log Log
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatal(err)
	}
	outside := outsideReads(log.Output, log.Dir, Reads(t).Open)
	run := Run{CLI: log.CLI, Transcript: fmt.Sprintf("%x", sha256.Sum256(data)), OutsideReads: len(outside)}
	if log.Error == "" {
		run.Agent = &Measured{Version: log.Agent.Version, Model: log.Agent.Model, Config: log.Config}
	}
	for _, use := range outside {
		t.Logf("%s: the agent named a file outside its folder: %s", name, use)
	}
	if CallsModel() {
		keepLog(t, data, name+"-"+log.ID+".json")
	}
	return run, log
}

func keepLog(t testing.TB, data []byte, name string) {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(strings.TrimSpace(string(out)), "mint", "evals", name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// userRoots are where files of users are.
var userRoots = []string{"~", "$HOME", "${HOME}", "/Users", "/home", "/root", "/Volumes", "/mnt", "/media", "/srv"}

// inCommand finds the absolute paths, and those from the home folder or
// up from the current one, in a shell command.
var inCommand = regexp.MustCompile(`(?:^|[\s"'=:(<>|;&,])((?:~|\$HOME|\$\{HOME\}|\.\.|/)[^\s"'():<>|;&,]*)`)

// outsideReads lists the uses of tools that name a file of the user outside
// dir and the open folders. It finds plain attempts, not a path that a
// script puts together.
//
//	file tools  any path outside dir
//	Bash        paths in userRoots, and ../ that leads out of dir
func outsideReads(transcript, dir string, open []string) []string {
	// On macOS, temporary folders are links into /private.
	clean := func(path string) string { return strings.TrimPrefix(filepath.Clean(path), "/private") }
	in := func(path, folder string) bool {
		path, folder = clean(path), clean(folder)
		return path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/")
	}
	own := func(path string) bool {
		return slices.ContainsFunc(append([]string{dir}, open...), func(folder string) bool { return in(path, folder) })
	}
	var found []string
	for line := range strings.Lines(transcript) {
		var event struct {
			Type    string
			Message struct{ Content json.RawMessage }
		}
		var uses []struct {
			Type, Name string
			Input      struct {
				Path, Command string
				FilePath      string `json:"file_path"`
			}
		}
		if json.Unmarshal([]byte(line), &event) != nil || event.Type != "assistant" || json.Unmarshal(event.Message.Content, &uses) != nil {
			continue
		}
		for _, use := range uses {
			if use.Type != "tool_use" {
				continue
			}
			for _, path := range []string{use.Input.FilePath, use.Input.Path} {
				if path != "" && !filepath.IsAbs(path) {
					path = filepath.Join(dir, path)
				}
				if path != "" && !own(path) {
					found = append(found, use.Name+" "+path)
				}
			}
			for _, match := range inCommand.FindAllStringSubmatch(use.Input.Command, -1) {
				path := match[1]
				if strings.HasPrefix(path, "..") {
					if own(filepath.Join(dir, path)) {
						continue
					}
				} else if own(path) || !slices.ContainsFunc(userRoots, func(root string) bool { return in(path, root) }) {
					continue
				}
				found = append(found, use.Name+" "+use.Input.Command)
				break
			}
		}
	}
	return found
}
