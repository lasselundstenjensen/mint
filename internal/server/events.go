package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// lookEvery is how often an event stream looks for changes (ADR 0008).
const lookEvery = time.Second

// stopping is the context key of a channel that closes when the server
// begins to stop.
type stopping struct{}

// streamEvents sends a server-sent event for each PR or issue that
// changes, until the client leaves or the server stops (R-ARCH-08).
//
//	event: pr.changed
//	data: {"id":"01J…"}
func streamEvents(svc *api.Service, w http.ResponseWriter, r *http.Request) {
	changes, err := svc.Changes(r.Context())
	if err != nil {
		reply(w, r, nil, err)
		return
	}
	stop, _ := r.Context().Value(stopping{}).(<-chan struct{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	out.Flush() // the client now knows it misses nothing from here on

	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-stop:
			return
		case <-tick.C:
		}
		events, err := changes.Next(r.Context())
		if err != nil {
			if r.Context().Err() == nil {
				zerolog.Ctx(r.Context()).Error().Err(err).Msg("event stream failed")
			}
			return // browsers connect again by themselves
		}
		for _, e := range events {
			data, err := json.Marshal(map[string]string{"id": e.ID})
			if err != nil {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
		}
		if len(events) > 0 {
			out.Flush()
		}
	}
}
