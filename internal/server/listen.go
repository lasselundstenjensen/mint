package server

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
)

// Server is one run of the local server, with its own address and token.
type Server struct {
	http     *http.Server
	listener net.Listener
	token    string
	sync     *syncer
}

// Listen takes a free port on localhost only (R-UI-04) and makes the
// run's token. Requests are answered once Serve runs; the browser may
// connect before that and waits.
func Listen(svc *api.Service) (*Server, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	// Two rand.Text values: over 256 random bits.
	token := rand.Text() + rand.Text()
	sync := newSyncer(svc)
	handler := guard(sync.afterChanges(handlers(svc, sync)), token, l.Addr().String())
	return &Server{
		http:     &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second},
		listener: l,
		token:    token,
		sync:     sync,
	}, nil
}

// URL is the address that signs a browser in and shows the review UI.
func (s *Server) URL() string { return "http://" + s.listener.Addr().String() + "/?token=" + s.token }

// Serve answers requests and syncs records in the background until ctx
// ends, then lets the running requests finish for up to five seconds.
func (s *Server) Serve(ctx context.Context) error {
	// Requests keep ctx's logger but not its end; event streams, which
	// never finish by themselves, watch stopping.
	base := context.WithValue(context.WithoutCancel(ctx), stopping{}, ctx.Done())
	s.http.BaseContext = func(net.Listener) context.Context { return base }
	syncing, stopSync := context.WithCancel(ctx)
	synced := make(chan struct{})
	go func() {
		defer close(synced)
		s.sync.run(syncing)
	}()
	defer func() {
		stopSync()
		<-synced
	}()
	failed := make(chan error, 1)
	go func() { failed <- s.http.Serve(s.listener) }()
	zerolog.Ctx(ctx).Info().Str("address", s.listener.Addr().String()).Msg("review UI started")
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.http.Shutdown(end); errors.Is(err, context.DeadlineExceeded) {
		return s.http.Close()
	} else if err != nil {
		return err
	}
	return nil
}
