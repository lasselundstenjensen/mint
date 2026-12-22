package core

import (
	"fmt"
	"strings"
	"time"
)

// Strategy is how a PR lands (R-MRG-03).
type Strategy string

const (
	StrategyRebase Strategy = "rebase" // each commit rebased onto the target tip
	StrategySquash Strategy = "squash" // one commit with the PR's whole change
)

// Landing records how a PR landed (R-MRG-10).
type Landing struct {
	Strategy  Strategy `json:"strategy"`
	Revision  int      `json:"revision"`  // the approved revision that landed
	Target    string   `json:"target"`    // the target branch
	From      string   `json:"from"`      // target tip before landing
	To        string   `json:"to"`        // target tip after landing
	Commits   []string `json:"commits"`   // the landed commits, oldest first
	Approvers []string `json:"approvers"` // "Name <email>" of the current revision's approvers
	Checks    []string `json:"checks"`    // the required, then pre-land, checks that passed
}

// ReadyToLand returns nil when the PR may land under its policy: approved
// (which needs no open escalations) and every required check passed on
// the current revision (R-MRG-01). Otherwise it says what is missing.
func (p *PR) ReadyToLand() error {
	if p.Terminal() {
		return ruleErr("PR %s is %s", p.ID, p.State)
	}
	var missing []string
	if p.State != StateApproved {
		missing = append(missing, fmt.Sprintf("not approved (state %s)", p.State))
	}
	checks := p.CurrentChecks()
	for _, name := range p.Policy.RequiredChecks {
		if checks[name].Status != CheckPass {
			missing = append(missing, fmt.Sprintf("check %q has not passed on revision %d", name, p.Current().Number))
		}
	}
	if len(missing) > 0 {
		return ruleErr("PR %s cannot land: %s", p.ID, strings.Join(missing, "; "))
	}
	return nil
}

// Land records that the PR landed from its current revision. It fills in
// the revision, target and approvers, and lists the required checks
// before the pre-land checks the caller ran; the caller gives the strategy,
// resulting commits and those pre-land checks.
func (p *PR) Land(id string, at time.Time, actor Actor, l Landing) (Record, error) {
	if err := p.ReadyToLand(); err != nil {
		return Record{}, err
	}
	if len(l.Commits) == 0 || l.To != l.Commits[len(l.Commits)-1] {
		return Record{}, ruleErr("a landing needs its commits, ending at the new target tip")
	}
	l.Revision, l.Target = p.Current().Number, p.TargetBranch
	l.Approvers = TrailersFor(p, "").ReviewedBy
	l.Checks = append(append([]string{}, p.Policy.RequiredChecks...), l.Checks...)
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordLanded, At: at, Actor: actor, Landing: &l}, nil
}
