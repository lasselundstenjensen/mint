package core

import (
	"errors"
	"testing"
)

// TestNewAgent: an agent has an email of its own, made from its name, so
// it is never taken for the human who runs mint.
//
//	reviewer          reviewer@agents.mint.invalid
//	security-review2  security-review2@agents.mint.invalid
//	"", "a b", "A@b"  refused: not a plain name
func TestNewAgent(t *testing.T) {
	for _, name := range []string{"reviewer", "security-review2"} {
		want := Actor{Name: name, Email: name + "@agents.mint.invalid", Kind: Agent}
		if got, err := NewAgent(name); err != nil || got != want {
			t.Errorf("NewAgent(%q) = %+v, %v", name, got, err)
		}
	}
	for _, name := range []string{"", "a b", "A@b", "-x", "<x>"} {
		if got, err := NewAgent(name); !errors.Is(err, ErrRule) {
			t.Errorf("NewAgent(%q) = %+v, %v, want a rule violation", name, got, err)
		}
	}
}
