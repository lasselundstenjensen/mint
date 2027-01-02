package core

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Trailers link a landed commit to its review (R-MRG-02).
type Trailers struct {
	PR         string   // Mint-PR: the PR ID
	Revision   string   // Mint-Revision: head of the approved revision
	ReviewedBy []string // Reviewed-by: "Name <email>", one per approver
	Agent      string   // Mint-Agent: name@version (see agentWith), when an agent authored the commit
}

// TrailersFor returns the trailers for a commit of p landing from its
// current revision, written by the author with the given email.
func TrailersFor(p *PR, author string) Trailers {
	t := Trailers{PR: p.ID, Revision: p.Current().Head, Agent: p.agentWith(author)}
	for _, a := range p.Approvers() {
		t.ReviewedBy = append(t.ReviewedBy, fmt.Sprintf("%s <%s>", a.Name, a.Email))
	}
	return t
}

// agentWith names the agent with an email as name@version, the version being
// that of its latest run on the PR. It is the bare name when mint did not
// start the agent, and "" when no agent with that email worked on the PR.
func (p *PR) agentWith(email string) string {
	name := ""
	for _, r := range slices.Backward(p.Records) {
		if r.Actor.Kind != Agent || r.Actor.Email != email {
			continue
		}
		if r.Run != nil {
			return r.Actor.Name + "@" + r.Run.Version
		}
		name = r.Actor.Name
	}
	return name
}

// Approvers returns who approves the current revision, in the order they
// first reviewed it (see latestVerdicts).
func (p *PR) Approvers() []Actor {
	order, latest := p.latestVerdicts()
	var out []Actor
	for _, a := range order {
		if latest[a] == Approve {
			out = append(out, a)
		}
	}
	return out
}

func (t Trailers) lines() []string {
	out := []string{"Mint-PR: " + t.PR, "Mint-Revision: " + t.Revision}
	for _, r := range t.ReviewedBy {
		out = append(out, "Reviewed-by: "+r)
	}
	if t.Agent != "" {
		out = append(out, "Mint-Agent: "+t.Agent)
	}
	return out
}

var trailerLine = regexp.MustCompile(`^[A-Za-z0-9-]+: \S`)

// AddTo returns msg with the trailers appended: to its trailer block when
// its last paragraph is one, otherwise as a new last paragraph.
func (t Trailers) AddTo(msg string) string {
	msg = strings.TrimRight(msg, "\n")
	paras := strings.Split(msg, "\n\n")
	last := paras[len(paras)-1]
	sep := "\n\n"
	if len(paras) > 1 && isTrailerBlock(last) {
		sep = "\n"
	}
	return msg + sep + strings.Join(t.lines(), "\n") + "\n"
}

func isTrailerBlock(para string) bool {
	for _, l := range strings.Split(para, "\n") {
		if !trailerLine.MatchString(l) {
			return false
		}
	}
	return true
}

// ParseTrailers reads mint's trailers from a commit message's last
// paragraph.
func ParseTrailers(msg string) Trailers {
	paras := strings.Split(strings.TrimRight(msg, "\n"), "\n\n")
	var t Trailers
	for _, l := range strings.Split(paras[len(paras)-1], "\n") {
		key, value, ok := strings.Cut(l, ": ")
		if !ok {
			continue
		}
		switch key {
		case "Mint-PR":
			t.PR = value
		case "Mint-Revision":
			t.Revision = value
		case "Reviewed-by":
			t.ReviewedBy = append(t.ReviewedBy, value)
		case "Mint-Agent":
			t.Agent = value
		}
	}
	return t
}
