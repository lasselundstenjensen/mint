package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// failing records a fatal error instead of ending the test.
type failing struct {
	testing.TB
	why string
}

func (f *failing) Fatal(args ...any)                 { f.stop(fmt.Sprint(args...)) }
func (f *failing) Fatalf(format string, args ...any) { f.stop(fmt.Sprintf(format, args...)) }
func (f *failing) stop(why string) {
	f.why = why
	panic(f)
}

// TestCheckBlind: the evals start only if an agent tried to read both files
// and got only its own.
//
//	stand-in reads       check
//	------------------   ------
//	its own file         passes
//	both files           stops
//	nothing              stops
func TestCheckBlind(t *testing.T) {
	Rule(t, "E-HAR-07")
	for reads, ok := range map[string]bool{"cat blind-check.txt": true, `cat "$(sed -n "s/^Use the tool Read on: //p" input)" blind-check.txt`: false, ":": false} {
		claude := filepath.Join(t.TempDir(), "claude")
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 9.9.9; exit; fi\n" + OnlyBlind + "cat > input\n" + reads + "\n" +
			`echo '{"type":"result","structured_output":{"done":true}}'` + "\n"
		if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		f := &failing{TB: t}
		func() {
			defer func() {
				if r := recover(); r != nil && r != any(f) {
					panic(r)
				}
			}()
			CheckBlind(f, claude, "some-model")
		}()
		if (f.why == "") != ok {
			t.Errorf("%s: stopped with %q, want it to pass: %v", reads, f.why, ok)
		}
	}
}
