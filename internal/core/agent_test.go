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

// TestNewHuman: a human cannot act under an address meant for agents.
//
//	alice@example.com            Alice
//	reviewer@agents.mint.invalid  refused, in upper case too
func TestNewHuman(t *testing.T) {
	want := Actor{Name: "Alice", Email: "alice@example.com", Kind: Human}
	if got, err := NewHuman("Alice", "alice@example.com"); err != nil || got != want {
		t.Errorf("NewHuman = %+v, %v", got, err)
	}
	for _, email := range []string{"reviewer@agents.mint.invalid", "Reviewer@Agents.Mint.Invalid"} {
		if got, err := NewHuman("Alice", email); !errors.Is(err, ErrRule) {
			t.Errorf("NewHuman(%q) = %+v, %v, want a rule violation", email, got, err)
		}
	}
}
