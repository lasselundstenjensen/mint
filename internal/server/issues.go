package server

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// issueRoutes are the API's operations on issues, labels and the status
// overview, by ServeMux pattern.
func issueRoutes(svc *api.Service) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /api/v1/issues": func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			out, err := svc.ListIssues(r.Context(), api.IssueFilter{State: q.Get("state"), Label: q.Get("label")})
			reply(w, r, out, err)
		},
		"GET /api/v1/issues/{id}": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.GetIssue(r.Context(), r.PathValue("id"))
			reply(w, r, out, err)
		},
		"GET /api/v1/labels": func(w http.ResponseWriter, r *http.Request) { reply(w, r, svc.LabelOptions(), nil) },
		"GET /api/v1/status": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.Status(r.Context())
			reply(w, r, out, err)
		},
		"POST /api/v1/issues": mutate(func(ctx context.Context, _ string, in api.AddIssueInput) (any, error) {
			return svc.AddIssue(ctx, in)
		}),
		"POST /api/v1/issues/{id}/edit": mutate(func(ctx context.Context, id string, in editInput) (any, error) {
			if in.Title == nil || in.Body == nil {
				return nil, fmt.Errorf("%w: give both title and body, since both are replaced", errBadRequest)
			}
			return svc.EditIssue(ctx, id, *in.Title, *in.Body, in.AgentName)
		}),
		"POST /api/v1/issues/{id}/state": mutate(func(ctx context.Context, id string, in issueStateInput) (any, error) {
			return svc.SetIssueState(ctx, id, in.State, in.AgentName)
		}),
		"POST /api/v1/issues/{id}/labels": mutate(func(ctx context.Context, id string, in labelInput) (any, error) {
			return svc.SetLabel(ctx, id, in.Label, !in.Remove, in.AgentName)
		}),
		"POST /api/v1/issues/{id}/assignees": mutate(func(ctx context.Context, id string, in assigneeInput) (any, error) {
			return svc.SetAssignee(ctx, id, in.Email, !in.Remove, in.AgentName)
		}),
		"POST /api/v1/issues/{id}/comments": mutate(func(ctx context.Context, id string, in issueCommentInput) (any, error) {
			return svc.CommentIssue(ctx, id, in.Body, in.AgentName)
		}),
		"POST /api/v1/issues/{id}/links": mutate(func(ctx context.Context, id string, in linkInput) (any, error) {
			return svc.LinkIssue(ctx, id, in.PR, in.AgentName)
		}),
	}
}

// editInput replaces an issue's title and body.
type editInput struct {
	Title     *string `json:"title"`
	Body      *string `json:"body"`
	AgentName string  `json:"agent"`
}

// issueStateInput closes or reopens an issue.
type issueStateInput struct {
	State     string `json:"state"`
	AgentName string `json:"agent"`
}

// labelInput adds a label, or removes it.
type labelInput struct {
	Label     string `json:"label"`
	Remove    bool   `json:"remove"`
	AgentName string `json:"agent"`
}

// assigneeInput adds an assignee, or removes them.
type assigneeInput struct {
	Email     string `json:"email"`
	Remove    bool   `json:"remove"`
	AgentName string `json:"agent"`
}

type issueCommentInput struct {
	Body      string `json:"body"`
	AgentName string `json:"agent"`
}

// linkInput links an issue to a PR.
type linkInput struct {
	PR        string `json:"pr"`
	AgentName string `json:"agent"`
}
