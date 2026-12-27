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

var pages = template.Must(template.New("").Funcs(template.FuncMap{"short": api.ShortID}).ParseFS(uiFiles, "ui/*.html"))

// uiRoutes are the review UI's pages and files by ServeMux pattern. Pages
// call the service API in-process, like the JSON routes (ADR 0008).
func uiRoutes(svc *api.Service) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /{$}":           func(w http.ResponseWriter, r *http.Request) { prListPage(svc, w, r) },
		"GET /prs/{id}":      func(w http.ResponseWriter, r *http.Request) { prPage(svc, w, r) },
		"GET /prs/{id}/diff": func(w http.ResponseWriter, r *http.Request) { diffPage(svc, w, r) },
		"GET /style.css": func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, uiFiles, "ui/style.css")
		},
		"POST /prs/{id}/reviews": func(w http.ResponseWriter, r *http.Request) { submitReview(svc, w, r) },
	}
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
	render(w, r, "prs.html", map[string]any{"Tabs": tabs, "Current": tabs[at], "PRs": prs})
}

// prPage shows one PR: its description, its reviews, and first the
// escalations that still wait for a human's answer (R-UI-06).
func prPage(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	showPR(svc, w, r, http.StatusOK, reviewForm{})
}

// reviewForm is what was typed in the review form, and why mint refused it.
type reviewForm struct {
	Verdict, Body, Error string
}

// submitReview records the review form of the PR's page and goes back to
// the page. A review mint refuses shows the page again with the reason
// and what was typed.
func submitReview(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.Atoi(r.PostFormValue("revision"))
	if err != nil {
		pageError(w, r, fmt.Errorf("%w: the form names no revision", errBadRequest))
		return
	}
	form := reviewForm{Verdict: r.PostFormValue("verdict"), Body: strings.ReplaceAll(r.PostFormValue("body"), "\r\n", "\n")}
	pr, err := svc.SubmitReview(r.Context(), api.ReviewInput{PR: r.PathValue("id"), Revision: revision, Verdict: form.Verdict, Body: form.Body})
	switch {
	case errors.Is(err, api.ErrRule):
		form.Error = err.Error()
		showPR(svc, w, r, statusOf(err), form)
	case err != nil:
		pageError(w, r, err)
	default:
		http.Redirect(w, r, "/prs/"+pr.ID, http.StatusSeeOther)
	}
}

// showPR writes the PR's page with the review form filled in.
func showPR(svc *api.Service, w http.ResponseWriter, r *http.Request, status int, form reviewForm) {
	pr, err := svc.GetPR(r.Context(), r.PathValue("id"))
	if err != nil {
		pageError(w, r, err)
		return
	}
	var questions []api.Review
	for _, review := range pr.Reviews {
		if slices.Contains(pr.OpenEscalations, review.ID) {
			questions = append(questions, review)
		}
	}
	renderStatus(w, r, status, "pr.html", map[string]any{"PR": pr, "Questions": questions, "Form": form})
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
	render(w, r, "diff.html", map[string]any{"PR": pr, "Diff": diff})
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
