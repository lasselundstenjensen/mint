package api

import (
	"strings"
	"testing"
)

// TestAuthorAnswer turns the author agent's answer into a PR's title and
// description, or into a question for a human (R-AGT-05). The first row
// that applies decides:
//
//	an ADR is needed   →   question
//	a question         →   question
//	neither            →   title and description
func TestAuthorAnswer(t *testing.T) {
	const texts = `"title":"feat(shop): add discounts","what":"Adds them.","why":"The issue asks.","tested":"go test ./..."`
	const description = "## What changed\n\nAdds them.\n\n## Why\n\nThe issue asks.\n\n## How it was tested\n\ngo test ./..."
	const none = `"title":"","what":"","why":"","tested":""`
	for name, c := range map[string]struct {
		texts, question, adr string
		want                 Authored
	}{
		"done":             {texts, "", "", Authored{Title: "feat(shop): add discounts", Description: description}},
		"question":         {none, "Per item or per cart?", "", Authored{Question: "Per item or per cart?"}},
		"question and PR":  {texts, "Per item or per cart?", "", Authored{Question: "Per item or per cart?"}},
		"ADR":              {none, "", "Where to keep carts.", Authored{Question: "This needs an architecture decision record first: Where to keep carts."}},
		"ADR and question": {none, "Per item?", "Where to keep carts.", Authored{Question: "This needs an architecture decision record first: Where to keep carts.\n\nPer item?"}},
	} {
		got, err := authorFrom([]byte(`{` + c.texts + `,"question":"` + c.question + `","adr":"` + c.adr + `"}`))
		if err != nil || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, c.want)
		}
	}
}

// TestAuthorAnswerRefused: an answer that cannot become a PR is an error
// that says what is wrong.
func TestAuthorAnswerRefused(t *testing.T) {
	for name, c := range map[string]struct{ answer, want string }{
		"not JSON":          {`Done.`, "not JSON"},
		"no question field": {`{"title":"feat: x","what":"X.","why":"Y.","tested":"Z.","adr":""}`, "question"},
		"loose title":       {`{"title":"Add x","what":"X.","why":"Y.","tested":"Z.","question":"","adr":""}`, "header"},
		"not tested":        {`{"title":"feat: x","what":"X.","why":"Y.","tested":" ","question":"","adr":""}`, "how it was tested"},
	} {
		got, err := authorFrom([]byte(c.answer))
		if err == nil || !strings.Contains(err.Error(), "the author's answer cannot be used") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %+v, %v, want an error about %q", name, got, err, c.want)
		}
	}
}
