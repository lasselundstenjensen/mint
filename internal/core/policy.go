package core

// Policy is the part of the merge policy that decides when reviews approve
// a PR (R-POL-02). The API reads it from `.mint/policy.yaml`.
type Policy struct {
	RequiredApprovals   int
	AgentApprovalsCount bool
	AllowSelfApproval   bool
	RequiredChecks      []string // checks that must pass on the current revision to land
}

// counts reports whether an approval by reviewer counts towards the
// required approvals.
func (pol Policy) counts(reviewer Actor) bool {
	return reviewer.Kind != Agent || pol.AgentApprovalsCount
}
