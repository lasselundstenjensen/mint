package core

import (
	"regexp"
	"strings"
)

// agentDomain is the domain of every agent's email. It can never receive
// mail (RFC 2606).
const agentDomain = "agents.mint.invalid"

var agentName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// NewAgent is the agent with this name. Its email is its own: rules such
// as "authors cannot approve their own PR" compare emails, and must tell
// agents from each other and from the human who runs mint.
func NewAgent(name string) (Actor, error) {
	if !agentName.MatchString(name) {
		return Actor{}, ruleErr("%q is not an agent name: use lowercase letters, digits and dashes", name)
	}
	return Actor{Name: name, Email: name + "@" + agentDomain, Kind: Agent}, nil
}

// NewHuman is the human with this git identity. Anyone can put any email
// in git's config, so one that belongs to an agent is refused.
func NewHuman(name, email string) (Actor, error) {
	if strings.HasSuffix(strings.ToLower(email), "@"+agentDomain) {
		return Actor{}, ruleErr("git user.email is %s, which belongs to an agent: set your own with git config user.email", email)
	}
	return Actor{Name: name, Email: email, Kind: Human}, nil
}
