package server

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// uiFiles holds the UI's templates and stylesheet. They are compiled into
// the binary; nothing is read from disk when mint runs.
//
//go:embed ui
var uiFiles embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{"short": api.ShortID, "open": isOpen, "firstLine": firstLine}).ParseFS(uiFiles, "ui/*.html"))

// isOpen reports whether the PR still takes reviews.
func isOpen(pr *api.PR) bool { return pr.State != "closed" && pr.State != "merged" }

// firstLine leaves out the details git adds on further lines.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// uiRoutes are the review UI's pages and files by ServeMux pattern. Pages
// call the service API in-process, like the JSON routes (ADR 0008).
func uiRoutes(svc *api.Service, sync *syncer) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /{$}":                 func(w http.ResponseWriter, r *http.Request) { prListPage(svc, w, r) },
		"GET /issues/{id}":         func(w http.ResponseWriter, r *http.Request) { showIssue(svc, w, r, http.StatusOK, "") },
		"POST /issues/{id}/answer": func(w http.ResponseWriter, r *http.Request) { answerQuestion(svc, w, r) },
		"GET /prs/{id}":            func(w http.ResponseWriter, r *http.Request) { prPage(svc, w, r) },
		"GET /prs/{id}/diff":       func(w http.ResponseWriter, r *http.Request) { diffPage(svc, w, r) },
		"GET /sync":                func(w http.ResponseWriter, r *http.Request) { syncPart(sync, w, r) },
		"GET /style.css":           uiFile("style.css"),
		"GET /live.js":             uiFile("live.js"),
		// Unchanged from npm, both 0BSD (ADR 0008): dist/htmx.min.js of
		// htmx.org and dist/sse.min.js of htmx-ext-sse.
		"GET /htmx.js":           uiFile("htmx-2.0.11.min.js"),
		"GET /htmx-sse.js":       uiFile("htmx-ext-sse-2.2.4.min.js"),
		"GET /prs/{id}/comment":  commentBox,
		"POST /prs/{id}/reviews": func(w http.ResponseWriter, r *http.Request) { submitReview(svc, w, r) },
		"POST /prs/{id}/threads": func(w http.ResponseWriter, r *http.Request) { changeThread(svc, w, r) },
	}
}

// syncPart is the bottom of every page: when records were last shared with
// other clones, and what went wrong if they were not. It is empty until
// the first sync has ended.
func syncPart(sync *syncer, w http.ResponseWriter, r *http.Request) {
	state := sync.last.Load()
	if state == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	render(w, r, "sync", state)
}

// uiFile serves one embedded file.
func uiFile(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, uiFiles, "ui/"+name) }
}

// filter is one tab of the PR list (R-UI-05).
type filter struct {
	Name, Label string
	Empty       string // shown when no PR matches
	match       func(api.PRSummary) bool
	Count       int
}

// filters returns the PR list's tabs, the default first. Every PR is in
// exactly one.
func filters() []filter {
	closed := func(p api.PRSummary) bool { return p.State == "closed" || p.State == "merged" }
	return []filter{
		{Name: "needs-review", Label: "Needs human review", Empty: "Nothing needs human review.",
			match: func(p api.PRSummary) bool { return p.NeedsHumanReview }},
		{Name: "others", Label: "Other open", Empty: "No other open PRs.",
			match: func(p api.PRSummary) bool { return !p.NeedsHumanReview && !closed(p) }},
		{Name: "closed", Label: "Closed and merged", Empty: "No closed or merged PRs yet.", match: closed},
	}
}

// prListPage shows the PRs of the filter named by ?show=, by default
// those that need human review.
func prListPage(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	tabs := filters()
	show := r.URL.Query().Get("show")
	if show == "" {
		show = tabs[0].Name
	}
	at := slices.IndexFunc(tabs, func(f filter) bool { return f.Name == show })
	if at < 0 {
		pageError(w, r, fmt.Errorf("%w: no filter %q", errBadRequest, show))
		return
	}
	all, err := svc.ListPRs(r.Context(), "")
	if err != nil {
		pageError(w, r, err)
		return
	}
	var prs []api.PRSummary
	for _, p := range all {
		for i := range tabs {
			if !tabs[i].match(p) {
				continue
			}
			tabs[i].Count++
			if i == at {
				prs = append(prs, p)
			}
		}
	}
	var asked []api.IssueSummary // shown with the PRs that need a human
	if at == 0 {
		if asked, err = svc.ListIssues(r.Context(), api.IssueFilter{State: "open"}); err != nil {
			pageError(w, r, err)
			return
		}
		asked = slices.DeleteFunc(asked, func(is api.IssueSummary) bool { return is.Question == nil })
	}
	render(w, r, "prs.html", map[string]any{"Tabs": tabs, "Current": tabs[at], "PRs": prs, "Asked": asked})
}

// showIssue shows an issue with its comments and, if an agent waits for one,
// a form for the answer. refused says why mint did not take the last answer.
func showIssue(svc *api.Service, w http.ResponseWriter, r *http.Request, status int, refused string) {
	is, err := svc.GetIssue(r.Context(), r.PathValue("id"))
	if err != nil {
		pageError(w, r, err)
		return
	}
	renderStatus(w, r, status, "issue.html", map[string]any{"Issue": is, "Refused": refused, "Answer": formText(r.PostFormValue("answer"))})
}

// answerQuestion records the answer as a comment on the issue. The next
// mint run goes on with the issue.
func answerQuestion(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	is, err := svc.CommentIssue(r.Context(), r.PathValue("id"), formText(r.PostFormValue("answer")), "")
	switch {
	case errors.Is(err, api.ErrRule):
		showIssue(svc, w, r, statusOf(err), err.Error())
	case err != nil:
		pageError(w, r, err)
	default:
		http.Redirect(w, r, "/issues/"+is.ID, http.StatusSeeOther)
	}
}

// prPage shows one PR: its description, its reviews, and first the
// escalations that still wait for a human's answer (R-UI-06).
func prPage(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	showPR(svc, w, r, http.StatusOK, reviewForm{}, refusedChange{})
}

// reviewForm is what was typed in the review form, and why mint refused it.
type reviewForm struct {
	Revision             int // the one reviewed
	Verdict, Body, Error string
	Comments             []api.CommentInput
}

// readReviewForm reads the form. Each comment box sends a path, a line and
// a comment; boxes left empty are dropped.
func readReviewForm(r *http.Request) (reviewForm, error) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		return reviewForm{}, fmt.Errorf("%w: the form names no revision", errBadRequest)
	}
	f := reviewForm{Revision: revision, Verdict: r.PostFormValue("verdict"), Body: formText(r.PostFormValue("body"))}
	paths, lines, comments := r.PostForm["path"], r.PostForm["line"], r.PostForm["comment"]
	if len(paths) != len(comments) || len(lines) != len(comments) {
		return reviewForm{}, fmt.Errorf("%w: %d comments, %d paths and %d lines", errBadRequest, len(comments), len(paths), len(lines))
	}
	for i, comment := range comments {
		if strings.TrimSpace(comment) == "" {
			continue
		}
		line, err := strconv.Atoi(lines[i])
		if err != nil {
			return reviewForm{}, fmt.Errorf("%w: line must be a number, not %q", errBadRequest, lines[i])
		}
		f.Comments = append(f.Comments, api.CommentInput{Path: paths[i], StartLine: line, Body: formText(comment)})
	}
	return f, nil
}

// formText undoes the line endings browsers send.
func formText(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// commentsToText moves the line comments into the text, for when the lines
// they were written on may have moved.
func (f *reviewForm) commentsToText() {
	for _, c := range f.Comments {
		f.Body = strings.TrimSpace(fmt.Sprintf("%s\n\n%s line %d in revision %d: %s", f.Body, c.Path, c.StartLine, f.Revision, c.Body))
	}
	f.Comments = nil
}

// commentBox is the box HTMX puts under the diff line that was clicked.
func commentBox(w http.ResponseWriter, r *http.Request) {
	line, err := intParam(r, "line")
	if err != nil {
		pageError(w, r, err)
		return
	}
	render(w, r, "commentrow", api.CommentInput{Path: r.URL.Query().Get("path"), StartLine: line})
}

// submitReview records the review form of the PR's page and goes back to
// the page. A review mint refuses shows the page again with the reason
// and what was typed.
func submitReview(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	form, err := readReviewForm(r)
	if err != nil {
		pageError(w, r, err)
		return
	}
	pr, err := svc.SubmitReview(r.Context(), api.ReviewInput{PR: r.PathValue("id"), Revision: form.Revision,
		Verdict: form.Verdict, Body: form.Body, Comments: form.Comments})
	switch {
	case errors.Is(err, api.ErrRule):
		form.Error = err.Error()
		showPR(svc, w, r, statusOf(err), form, refusedChange{})
	case err != nil:
		pageError(w, r, err)
	default:
		http.Redirect(w, r, "/prs/"+pr.ID, http.StatusSeeOther)
	}
}

// refusedChange is a change to a line comment's thread that mint refused.
type refusedChange struct {
	Review  string
	Comment int
	Error   string
}

// changeThread replies to a line comment, or resolves or reopens its
// thread. HTMX swaps the page's live part for the one in the answer, so a
// review that is being written stays.
func changeThread(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	comment, err := strconv.Atoi(r.PostFormValue("comment"))
	if err != nil {
		pageError(w, r, fmt.Errorf("%w: comment must be a number, not %q", errBadRequest, r.PostFormValue("comment")))
		return
	}
	in := api.ThreadInput{PR: r.PathValue("id"), Review: r.PostFormValue("review"), Comment: comment,
		Action: r.PostFormValue("action"), Body: formText(r.PostFormValue("body"))}
	_, err = svc.ChangeThread(r.Context(), in)
	switch {
	case errors.Is(err, api.ErrRule):
		showPR(svc, w, r, statusOf(err), reviewForm{}, refusedChange{Review: in.Review, Comment: in.Comment, Error: err.Error()})
	case err != nil:
		pageError(w, r, err)
	default:
		showPR(svc, w, r, http.StatusOK, reviewForm{}, refusedChange{})
	}
}

// showPR writes the PR's page with the review form filled in, and at the
// thread it belongs to, the change that was refused.
func showPR(svc *api.Service, w http.ResponseWriter, r *http.Request, status int, form reviewForm, refused refusedChange) {
	pr, err := svc.GetPR(r.Context(), r.PathValue("id"))
	if err != nil {
		pageError(w, r, err)
		return
	}
	if form.Revision != pr.Revision {
		form.commentsToText()
	}
	var questions []api.Review
	for _, review := range pr.Reviews {
		if slices.Contains(pr.OpenEscalations, review.ID) {
			questions = append(questions, review)
		}
	}
	renderStatus(w, r, status, "pr.html", map[string]any{"PR": pr, "Questions": questions, "Form": form, "Refused": refused})
}

// diffPage shows what revision ?to= (by default the current one) changes
// since its merge base, or since revision ?from= (R-UI-06).
func diffPage(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	from, err := intParam(r, "from")
	if err != nil {
		pageError(w, r, err)
		return
	}
	to, err := intParam(r, "to")
	if err != nil {
		pageError(w, r, err)
		return
	}
	pr, err := svc.GetPR(r.Context(), r.PathValue("id"))
	if err != nil {
		pageError(w, r, err)
		return
	}
	var diff *api.Diff
	if from == 0 {
		diff, err = svc.Diff(r.Context(), pr.ID, to)
	} else {
		diff, err = svc.Interdiff(r.Context(), pr.ID, from, to)
	}
	if err != nil {
		pageError(w, r, err)
		return
	}
	// Comments can be anchored to the lines of this diff only (R-REV-02).
	reviewable := isOpen(pr) && diff.FromRevision == 0 && diff.ToRevision == pr.Revision
	render(w, r, "diff.html", map[string]any{"PR": pr, "Diff": diff, "Reviewable": reviewable, "Form": reviewForm{}})
}

// render writes a page with status 200.
func render(w http.ResponseWriter, r *http.Request, name string, data any) {
	renderStatus(w, r, http.StatusOK, name, data)
}

// renderStatus writes a page. It renders to a buffer first, so a template
// that fails gives an error instead of half a page.
func renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	var buf bytes.Buffer
	if err := pages.ExecuteTemplate(&buf, name, data); err != nil {
		pageError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// pageError answers a page request with err as plain text.
func pageError(w http.ResponseWriter, r *http.Request, err error) {
	status := statusOf(err)
	if status == http.StatusInternalServerError {
		zerolog.Ctx(r.Context()).Error().Err(err).Str("path", r.URL.Path).Msg("page failed")
	}
	http.Error(w, err.Error(), status)
}
