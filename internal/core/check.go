package core

import (
	"strings"
	"time"
)

// CheckStatus is the outcome of a check run.
type CheckStatus string

const (
	CheckPass CheckStatus = "pass"
	CheckFail CheckStatus = "fail"
)

// Check is one result of a named check (test, lint, an eval suite) on one
// revision, from any runner (R-CHK-01, R-CHK-02).
type Check struct {
	Name     string      `json:"name"`
	Revision int         `json:"revision"`
	Head     string      `json:"head"`
	Status   CheckStatus `json:"status"`
	Log      string      `json:"log,omitempty"` // where the run's output is: a URL or a path
}

// CheckEntry is a check result with who recorded it and when.
type CheckEntry struct {
	Check
	ID    string
	Actor Actor
	At    time.Time
}

// RecordCheck validates a check result. It must be for the head of the
// current revision; results for any other commit are refused.
func (p *PR) RecordCheck(id string, at time.Time, actor Actor, c Check) (Record, error) {
	cur := p.Current()
	switch {
	case p.Terminal():
		return Record{}, ruleErr("PR %s is %s", p.ID, p.State)
	case strings.TrimSpace(c.Name) == "":
		return Record{}, ruleErr("a check result needs the check's name")
	case c.Status != CheckPass && c.Status != CheckFail:
		return Record{}, ruleErr("unknown check status %q: use pass or fail", c.Status)
	case c.Head != cur.Head:
		return Record{}, ruleErr("check %s ran on %s, but revision %d of PR %s is %s: run it on the current revision",
			c.Name, short(c.Head), cur.Number, p.ID, short(cur.Head))
	}
	c.Revision = cur.Number
	return Record{Schema: Schema, ID: id, PR: p.ID, Type: RecordChecked, At: at, Actor: actor, Check: &c}, nil
}

// CurrentChecks returns the latest result of each check on the current
// revision, by check name.
func (p *PR) CurrentChecks() map[string]CheckEntry {
	out := map[string]CheckEntry{}
	for _, c := range p.Checks {
		if c.Revision == p.Current().Number {
			out[c.Name] = c // Checks are in record order, so later results win
		}
	}
	return out
}
