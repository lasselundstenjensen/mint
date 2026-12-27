package core

import "regexp"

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
