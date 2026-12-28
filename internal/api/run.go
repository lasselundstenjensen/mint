package api

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
)

// SelectIssues picks the issues a run of the factory works on (R-FAC-01):
// the named ones in the order given, whatever their labels, or without
// names every open issue labelled factory, oldest first. An unknown or
// closed issue refuses the whole selection.
func (s *Service) SelectIssues(ctx context.Context, names []string) ([]IssueSummary, error) {
	if len(names) == 0 {
		return s.ListIssues(ctx, IssueFilter{State: string(core.IssueOpen), Label: config.FactoryLabel})
	}
	var selected []IssueSummary
	var refused []error
	for _, name := range names {
		is, err := s.loadIssue(ctx, name)
		switch {
		case err != nil:
			refused = append(refused, err)
		case is.State != core.IssueOpen:
			refused = append(refused, fmt.Errorf("%w: issue %s is closed: reopen it first", ErrRule, ShortID(is.ID)))
		case !slices.ContainsFunc(selected, func(o IssueSummary) bool { return o.ID == is.ID }):
			selected = append(selected, issueSummary(is))
		}
	}
	if len(refused) > 0 {
		return nil, errors.Join(refused...)
	}
	return selected, nil
}
