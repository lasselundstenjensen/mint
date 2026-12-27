package api

import (
	"context"
	"sort"

	"github.com/lasselundstenjensen/mint/internal/core"
)

// Event says that a PR or issue was created or changed (R-ARCH-08).
type Event struct {
	Type string `json:"type"` // pr.changed or issue.changed
	ID   string `json:"id"`
}

// Changes finds the PRs and issues that changed since the last look, by
// this process or any other.
type Changes struct {
	svc  *Service
	seen map[core.Item]string
}

// Changes starts looking for changes from now on.
func (s *Service) Changes(ctx context.Context) (*Changes, error) {
	seen, err := s.store.Versions(ctx)
	if err != nil {
		return nil, err
	}
	return &Changes{svc: s, seen: seen}, nil
}

// Next returns one event per item created or changed since the last call,
// oldest item first. An item that changed several times gives one event.
func (c *Changes) Next(ctx context.Context) ([]Event, error) {
	now, err := c.svc.store.Versions(ctx)
	if err != nil {
		return nil, err
	}
	var events []Event
	for item, version := range now {
		if c.seen[item] != version {
			events = append(events, Event{Type: string(item.Kind) + ".changed", ID: item.ID})
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].ID < events[j].ID })
	c.seen = now
	return events, nil
}
