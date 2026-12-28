// Package server serves the service API as JSON over local HTTP and the
// review UI, from one server (ADR 0008, R-ARCH-05). It uses
// only the service API (R-UI-03).
package server

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// openAPI describes the API (ADR 0008, R-ARCH-05).
//
//go:embed openapi.yaml
var openAPI []byte

// cookieName holds the run's token in the browser.
const cookieName = "mint_token"

// Handler serves the API and the review UI for svc. Every request must carry token and
// name host (the server's own address) in its Host header (ADR 0008).
func Handler(svc *api.Service, token, host string) http.Handler {
	return guard(handlers(svc, newSyncer(svc)), token, host)
}

// handlers answers the requests that guard lets through.
func handlers(svc *api.Service, sync *syncer) http.Handler {
	mux := http.NewServeMux()
	for pattern, h := range routes(svc) {
		mux.HandleFunc(pattern, h)
	}
	for pattern, h := range uiRoutes(svc, sync) {
		mux.HandleFunc(pattern, h)
	}
	return mux
}

// routes are the API's operations by ServeMux pattern; each one is in
// openapi.yaml (E-API-02).
func routes(svc *api.Service) map[string]http.HandlerFunc {
	all := issueRoutes(svc)
	maps.Copy(all, prRoutes(svc))
	maps.Copy(all, historyRoutes(svc))
	all["GET /api/v1/openapi.yaml"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(openAPI)
	}
	all["GET /api/v1/events"] = func(w http.ResponseWriter, r *http.Request) { streamEvents(svc, w, r) }
	return all
}

// prRoutes are the API's operations on PRs, by ServeMux pattern.
func prRoutes(svc *api.Service) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /api/v1/prs": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.ListPRs(r.Context(), r.URL.Query().Get("state"))
			reply(w, r, out, err)
		},
		"GET /api/v1/prs/{id}": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.GetPR(r.Context(), r.PathValue("id"))
			reply(w, r, out, err)
		},
		"GET /api/v1/prs/{id}/diff": func(w http.ResponseWriter, r *http.Request) {
			rev, err := intParam(r, "revision")
			if err != nil {
				reply(w, r, nil, err)
				return
			}
			out, err := svc.Diff(r.Context(), r.PathValue("id"), rev)
			reply(w, r, out, err)
		},
		"GET /api/v1/prs/{id}/interdiff": func(w http.ResponseWriter, r *http.Request) {
			from, err := intParam(r, "from")
			if err != nil {
				reply(w, r, nil, err)
				return
			}
			to, err := intParam(r, "to")
			if err != nil {
				reply(w, r, nil, err)
				return
			}
			out, err := svc.Interdiff(r.Context(), r.PathValue("id"), from, to)
			reply(w, r, out, err)
		},
		"POST /api/v1/prs": mutate(func(ctx context.Context, _ string, in api.OpenPRInput) (any, error) {
			return svc.OpenPR(ctx, in)
		}),
		"POST /api/v1/prs/{id}/state": mutate(func(ctx context.Context, id string, in stateInput) (any, error) {
			return svc.ActOnPR(ctx, id, in.Action, in.AgentName)
		}),
		"POST /api/v1/prs/{id}/revisions": mutate(func(ctx context.Context, id string, in revisionInput) (any, error) {
			return svc.UpdatePR(ctx, id, in.AgentName)
		}),
		"POST /api/v1/prs/{id}/reviews": mutate(func(ctx context.Context, id string, in api.ReviewInput) (any, error) {
			in.PR = id
			return svc.SubmitReview(ctx, in)
		}),
		"POST /api/v1/prs/{id}/amendments": mutate(func(ctx context.Context, id string, in api.AmendInput) (any, error) {
			in.PR = id
			return svc.AmendReview(ctx, in)
		}),
		"POST /api/v1/prs/{id}/threads": mutate(func(ctx context.Context, id string, in api.ThreadInput) (any, error) {
			in.PR = id
			return svc.ChangeThread(ctx, in)
		}),
		"POST /api/v1/prs/{id}/checks": mutate(func(ctx context.Context, id string, in api.CheckInput) (any, error) {
			in.PR = id
			return svc.RecordCheck(ctx, in)
		}),
		"POST /api/v1/prs/{id}/land": mutate(func(ctx context.Context, id string, in api.LandInput) (any, error) {
			in.PR = id
			return svc.Land(ctx, in)
		}),
	}
}

// historyRoutes check what is on a branch against its reviews.
func historyRoutes(svc *api.Service) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /api/v1/commits/{commit}/pr": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.Trace(r.Context(), r.PathValue("commit"))
			reply(w, r, out, err)
		},
		"GET /api/v1/verification": func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if q.Get("branch") == "" {
				reply(w, r, nil, fmt.Errorf("%w: name the branch to verify: ?branch=main", errBadRequest))
				return
			}
			out, err := svc.Verify(r.Context(), q.Get("branch"), q.Get("since"))
			reply(w, r, out, err)
		},
	}
}

// stateInput closes, reopens, readies or drafts a PR.
type stateInput struct {
	Action    string `json:"action"`
	AgentName string `json:"agent"`
}

// revisionInput records the source branch's head as a new revision.
type revisionInput struct {
	AgentName string `json:"agent"`
}

// mutate handles a request that changes something: it reads the JSON body as
// In, calls change with the ID in the path (if any) and replies.
func mutate[In any](change func(ctx context.Context, id string, in In) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in In
		if err := decodeBody(r, &in); err != nil {
			reply(w, r, nil, err)
			return
		}
		out, err := change(r.Context(), r.PathValue("id"), in)
		reply(w, r, out, err)
	}
}

// guard lets a request through only with the server's own Host and the
// run's token, from the Authorization header or the cookie. A token in
// the URL (the address mint review opens) becomes the cookie, and the
// browser is sent on to the same path without it.
//
//	Host is not ours        403
//	?token=<token>          303, sets the cookie
//	no or wrong token       401
//	otherwise               the API or page
func guard(next http.Handler, token, host string) http.Handler {
	ok := func(got string) bool { return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1 }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("token"); t != "" && ok(t) {
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if c, err := r.Cookie(cookieName); got == "" && err == nil {
			got = c.Value
		}
		if !ok(got) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// reply writes v as JSON, or err as {"error": …} with the status its
// kind maps to.
func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	status := http.StatusOK
	if err != nil {
		status = statusOf(err)
		if status == http.StatusInternalServerError {
			zerolog.Ctx(r.Context()).Error().Err(err).Str("path", r.URL.Path).Msg("API request failed")
		}
		v = map[string]string{"error": err.Error()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// errBadRequest marks a request the server cannot read: bad JSON or a
// query parameter of the wrong type.
var errBadRequest = errors.New("bad request")

// intParam reads an optional integer query parameter; missing is 0.
func intParam(r *http.Request, name string) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be a number, not %q", errBadRequest, name, v)
	}
	return n, nil
}

// decodeBody reads the request body as JSON into v, refusing unknown
// fields so a misspelt field is not silently ignored.
func decodeBody(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return nil
}

// statusOf maps the service API's error kinds to HTTP statuses.
func statusOf(err error) int {
	switch {
	case errors.Is(err, errBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, api.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, api.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, api.ErrRule), errors.Is(err, api.ErrConfig):
		return http.StatusUnprocessableEntity
	}
	return http.StatusInternalServerError
}
