package api

import (
	"context"
	"errors"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// SyncState says how up to date this clone is with the others.
type SyncState struct {
	Remote      string     `json:"remote"`       // empty when there is none to sync with
	LastSuccess *time.Time `json:"last_success"` // null when no sync has succeeded yet
	Problem     string     `json:"problem"`      // what went wrong just now; empty when all is well
}

// AutoSync shares records with the other clones and never fails: work goes
// on with the local records, and a problem is logged and returned
// (ADR 0009). It syncs with origin, or with the only remote there is.
//
//	no remote to use      nothing happens, all fields empty
//	synced                last success is now
//	synced, a conflict    last success is now, the problem names the item
//	remote unreachable    last success stays, the problem says why
func (s *Service) AutoSync(ctx context.Context) SyncState {
	sy, ok := s.store.(core.Syncer)
	if !ok {
		return SyncState{}
	}
	var state SyncState
	remote, err := sy.SyncRemote(ctx)
	if err == nil && remote == "" {
		return state
	}
	if err == nil {
		state.Remote = remote
		_, err = sy.Sync(ctx, remote)
	}
	if err != nil {
		zerolog.Ctx(ctx).Warn().Err(err).Str("remote", remote).Msg("sync failed")
		state.Problem = err.Error()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			state.Problem = remote + " did not answer in time"
		}
	}
	// Without cancel: a sync that ran out of time still says when one worked.
	last, err := sy.LastSync(context.WithoutCancel(ctx))
	if err != nil {
		zerolog.Ctx(ctx).Warn().Err(err).Msg("cannot read when the last sync was")
	} else if !last.IsZero() {
		state.LastSuccess = &last
	}
	return state
}
