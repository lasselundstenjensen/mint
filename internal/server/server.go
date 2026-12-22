// Package server serves the service API as JSON over local HTTP, and
// later the review UI, from one server (ADR 0007, R-ARCH-05). It uses
// only the service API (R-UI-03).
package server

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// openAPI describes the API (ADR 0007, R-ARCH-05).
//
//go:embed openapi.yaml
var openAPI []byte

// cookieName holds the run's token in the browser.
const cookieName = "mint_token"

// Handler serves the API for svc. Every request must carry token and
// name host (the server's own address) in its Host header (ADR 0007).
func Handler(svc *api.Service, token, host string) http.Handler {
	mux := http.NewServeMux()
	for pattern, h := range routes(svc) {
		mux.HandleFunc(pattern, h)
	}
	return guard(mux, token, host)
}

// routes are the API's operations by ServeMux pattern; each one is in
// openapi.yaml (E-API-02).
func routes(svc *api.Service) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /api/v1/openapi.yaml": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/yaml")
			w.Write(openAPI)
		},
		"GET /api/v1/prs": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.ListPRs(r.Context(), r.URL.Query().Get("state"))
			reply(w, r, out, err)
		},
		"GET /api/v1/prs/{id}": func(w http.ResponseWriter, r *http.Request) {
			out, err := svc.GetPR(r.Context(), r.PathValue("id"))
			reply(w, r, out, err)
		},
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
//	otherwise               the API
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

// statusOf maps the service API's error kinds to HTTP statuses.
func statusOf(err error) int {
	switch {
	case errors.Is(err, api.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, api.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, api.ErrRule), errors.Is(err, api.ErrConfig):
		return http.StatusUnprocessableEntity
	}
	return http.StatusInternalServerError
}
