package server

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/lasselundstenjensen/mint/internal/api"
)

const (
	// syncEvery is how often records are shared with other clones while
	// nothing changes here (ADR 0009).
	syncEvery = 30 * time.Second
	// syncTimeout ends a sync with a remote that hangs.
	syncTimeout = time.Minute
)

// syncer shares records with other clones in the background, so that no
// request waits for the network (ADR 0009). One sync runs at a time;
// changes made during it are shared by one more, right after.
//
//	start ───────────┐
//	change made here ├──► AutoSync
//	every 30 seconds ┘
type syncer struct {
	svc     *api.Service
	every   time.Duration
	changed chan struct{}                 // holds one signal: there is something to share
	last    atomic.Pointer[api.SyncState] // how the last sync went; nil before the first
}

func newSyncer(svc *api.Service) *syncer {
	return &syncer{svc: svc, every: syncEvery, changed: make(chan struct{}, 1)}
}

// run syncs until ctx ends.
func (s *syncer) run(ctx context.Context) {
	tick := time.NewTicker(s.every)
	defer tick.Stop()
	for {
		one, cancel := context.WithTimeout(ctx, syncTimeout)
		state := s.svc.AutoSync(one)
		cancel()
		s.last.Store(&state)
		select {
		case <-ctx.Done():
			return
		case <-s.changed:
		case <-tick.C:
		}
	}
}

// afterChanges asks for a sync after every request that may have changed
// something.
func (s *syncer) afterChanges(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if r.Method != http.MethodPost {
			return
		}
		select {
		case s.changed <- struct{}{}:
		default: // a sync is already asked for
		}
	})
}
