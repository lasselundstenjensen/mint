package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/eval"
)

// TestEvents: the event stream tells a client about a change while it is
// connected, as openapi.yaml describes it, and ends when the server stops
// (R-ARCH-08).
//
//	client                       server
//	GET /api/v1/events      ->   200 text/event-stream
//	(a review is posted)    <-   event: pr.changed
//	                             data: {"id":"<PR>"}
//	(the server stops)      <-   end of the stream, at once
func TestEvents(t *testing.T) {
	t.Parallel()
	eval.Rule(t, "E-API-04")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	svc, pr := openPR(t)
	srv, err := Listen(svc)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ctx) }()

	base := strings.TrimSuffix(srv.URL(), "/?token="+srv.token)
	req, err := http.NewRequest(http.MethodGet, base+"/api/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+srv.token)
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || ct != "text/event-stream" {
		t.Fatalf("status %d, %s", resp.StatusCode, ct)
	}
	if _, err := svc.SubmitReview(ctx, api.ReviewInput{PR: pr.ID, Verdict: "comment", Body: "Hm."}); err != nil {
		t.Fatal(err)
	}

	stream := bufio.NewReader(resp.Body)
	event := map[string]any{}
	for len(event) < 2 {
		line, err := stream.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended after %v: %v", event, err)
		}
		if field, value, ok := strings.Cut(strings.TrimSpace(line), ": "); ok && field != "" {
			event[field] = value
		}
	}
	const item = "#/paths/~1api~1v1~1events/get/responses/200/content/text~1event-stream/itemSchema"
	if err := compile(t, spec(t), item).Validate(event); err != nil {
		t.Errorf("%v does not match openapi.yaml: %v", event, err)
	}
	var data struct{ ID string }
	if err := json.Unmarshal([]byte(event["data"].(string)), &data); err != nil || event["event"] != "pr.changed" || data.ID != pr.ID {
		t.Errorf("event %v, want pr.changed with ID %s", event, pr.ID)
	}

	stopped := time.Now()
	stop()
	if _, err := io.ReadAll(stream); err != nil {
		t.Errorf("stream broke off: %v", err)
	}
	if err := <-served; err != nil {
		t.Error(err)
	}
	if took := time.Since(stopped); took > 3*time.Second {
		t.Errorf("stopping took %v with a client connected", took)
	}
}
