package system

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// TestSelectIssues picks the issues a run works on (R-FAC-01):
//
//	issue    state    labels         no IDs     named
//	------   ------   ------------   --------   --------
//	ready    open     factory        selected   selected
//	taken    open     factory        selected   selected   (and assigned)
//	plain    open     -              -          selected
//	done     closed   factory        -          refused
//
// Named issues keep the order given, each once. One bad name refuses them
// all, and the message lists every bad one. E-FAC-01 gets its tag once
// mint run uses the selection.
func TestSelectIssues(t *testing.T) {
	_, svc := setUp(t, "Alice")
	add := func(title string, labels ...string) string {
		t.Helper()
		is := must[*api.Issue](t)(svc.AddIssue(ctx, api.AddIssueInput{Title: title}))
		for _, l := range labels {
			must[*api.Issue](t)(svc.SetLabel(ctx, is.ID, l, true, ""))
		}
		return is.ID
	}
	if got := must[[]api.IssueSummary](t)(svc.SelectIssues(ctx, nil)); len(got) != 0 {
		t.Errorf("without issues: %v", got)
	}
	ready, plain := add("feat: ready", "factory"), add("feat: plain")
	taken, done := add("fix: taken", "factory"), add("fix: done", "factory")
	must[*api.Issue](t)(svc.SetAssignee(ctx, taken, "bob@example.com", true, ""))
	must[*api.Issue](t)(svc.SetIssueState(ctx, done, "closed", ""))

	for _, c := range []struct{ names, want []string }{
		{nil, []string{ready, taken}},
		{[]string{plain}, []string{plain}},
		{[]string{taken, api.ShortID(plain), taken}, []string{taken, plain}},
	} {
		var got []string
		for _, is := range must[[]api.IssueSummary](t)(svc.SelectIssues(ctx, c.names)) {
			got = append(got, is.ID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("select %v = %v, want %v", c.names, got, c.want)
		}
	}

	got, err := svc.SelectIssues(ctx, []string{ready, "NOPE", api.ShortID(done)})
	if got != nil || !errors.Is(err, api.ErrNotFound) || !errors.Is(err, api.ErrRule) ||
		!strings.Contains(err.Error(), "NOPE") || !strings.Contains(err.Error(), api.ShortID(done)+" is closed") {
		t.Errorf("unknown and closed: %v, %v", got, err)
	}
}
