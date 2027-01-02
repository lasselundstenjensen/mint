package core

import "regexp"

// secrets are the forms of credentials that can be told apart from other
// text. A password without a form of its own is not found.
var secrets = []struct {
	kind string
	form *regexp.Regexp
}{
	{"a private key", regexp.MustCompile(`-----BEGIN ([A-Z]+ )*PRIVATE KEY( BLOCK)?-----`)},
	{"an AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[A-Z2-7]{16}\b`)},
	{"a GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{80})`)},
	{"a GitLab token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20}`)},
	{"an Anthropic API key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{24}`)},
	{"an OpenAI or OpenRouter API key", regexp.MustCompile(`\bsk-((proj|svcacct)-[A-Za-z0-9_-]{32}|(or-v1-)?[A-Za-z0-9]{48})`)},
	{"a Google API key", regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{35}`)},
	{"a Slack token", regexp.MustCompile(`\bxox[abeoprs]-[0-9]+-[A-Za-z0-9-]{10}`)},
	{"a Stripe live key", regexp.MustCompile(`\b[sr]k_live_[A-Za-z0-9]{24}`)},
}

// FindSecret names the kind of credential that a text holds, or returns ""
// when it holds none (R-AGT-10). It never returns the credential itself, so
// the answer is safe to log.
func FindSecret(text string) string {
	for _, s := range secrets {
		if s.form.MatchString(text) {
			return s.kind
		}
	}
	return ""
}
