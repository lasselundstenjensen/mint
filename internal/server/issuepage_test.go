package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestAnswerQuestion: the front page shows what an agent asked on an issue,
// and the issue's page takes the answer.
//
//	step                         front page       the issue's page
//	--------------------------   --------------   -----------------------
//	the author asks              the question     the question, a form
//	Bob sends an empty answer                     422, why, the form
//	Bob answers                  nothing          question and answer, no form
func TestAnswerQuestion(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-UI-01")
	svc, h, _ := reviewedPRService(t)
	is, err := svc.AddIssue(t.Context(), api.AddIssueInput{Title: "Discounts <b>now</b>", Body: "5 % off."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CommentIssue(t.Context(), is.ID, "Per item or per cart?", "author"); err != nil {
		t.Fatal(err)
	}
	path := "/issues/" + is.ID
	page := func(path string) string { return get(t, h, path, host, token).Body.String() }

	const asks = "author (agent) needs an answer before it can go on with this issue: Per item or per cart?"
	if front := page("/"); !strings.Contains(text(front), asks) || !strings.Contains(front, `<a href="`+path+`">Discounts &lt;b&gt;now&lt;/b&gt;</a>`) {
		t.Errorf("front page:\n%s", front)
	}
	if got := page(path); !strings.Contains(text(got), "5 % off.") || !strings.Contains(got, "Send answer") {
		t.Errorf("issue page:\n%s", got)
	}
	if rec := postForm(h, path+"/answer", url.Values{"answer": {" "}}); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), `role="alert"`) || !strings.Contains(rec.Body.String(), "Send answer") {
		t.Errorf("empty answer: status %d\n%s", rec.Code, rec.Body)
	}
	if rec := postForm(h, path+"/answer", url.Values{"answer": {"Per cart.\r\nAlways."}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != path {
		t.Fatalf("answer: status %d to %q: %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	if is, err = svc.GetIssue(t.Context(), is.ID); err != nil || is.Question != nil || len(is.Comments) != 2 ||
		is.Comments[1].Body != "Per cart.\nAlways." || is.Comments[1].Author.Name != "Bob" {
		t.Errorf("issue after the answer: %+v, %v", is, err)
	}
	if front := page("/"); strings.Contains(front, "Per item or per cart?") {
		t.Error("the front page still asks")
	}
	if got := page(path); strings.Contains(got, "Send answer") || !strings.Contains(text(got), "Per cart.") {
		t.Errorf("issue page after the answer:\n%s", got)
	}
	if rec := get(t, h, "/issues/01ARZ3NDEKTSV4RRFFQ69G5FAV", host, token); rec.Code != http.StatusNotFound {
		t.Errorf("unknown issue: status %d", rec.Code)
	}
}
