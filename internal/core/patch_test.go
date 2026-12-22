package core

import (
	"testing"

	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestPatchEquivalent: rebased commits match the reviewed ones when each
// commit has the same patch-id, in the same order (R-MRG-06).
//
//	reviewed   rebased    equivalent
//	[a b]      [a b]      yes
//	[a b]      [a c]      no   (content changed during rebase)
//	[a b]      [b a]      no   (order changed)
//	[a b]      [a]        no   (commit dropped)
//	[a ""]     [a ""]     yes  (an empty commit has no patch-id)
func TestPatchEquivalent(t *testing.T) {
	eval.Rule(t, "E-MRG-05")
	cases := []struct {
		reviewed, rebased []string
		want              bool
	}{
		{[]string{"a", "b"}, []string{"a", "b"}, true},
		{[]string{"a", "b"}, []string{"a", "c"}, false},
		{[]string{"a", "b"}, []string{"b", "a"}, false},
		{[]string{"a", "b"}, []string{"a"}, false},
		{[]string{"a", ""}, []string{"a", ""}, true},
	}
	for _, c := range cases {
		if got := PatchEquivalent(c.reviewed, c.rebased); got != c.want {
			t.Errorf("PatchEquivalent(%v, %v) = %v, want %v", c.reviewed, c.rebased, got, c.want)
		}
	}
}
