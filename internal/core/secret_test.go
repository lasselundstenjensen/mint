package core

import (
	"strings"
	"testing"
)

// TestFindSecret: made-up credentials are found by their form. They are put
// together here, so that no scanner takes this file for a leak.
func TestFindSecret(t *testing.T) {
	t.Parallel()
	x := func(n int) string { return strings.Repeat("A", n) }
	for text, want := range map[string]string{
		"-----BEGIN " + "PRIVATE KEY-----":           "a private key",
		"-----BEGIN OPENSSH " + "PRIVATE KEY-----":   "a private key",
		"-----BEGIN PGP " + "PRIVATE KEY BLOCK-----": "a private key",
		"AKIA" + x(16):                "an AWS access key",
		"token=ghp_" + x(36):          "a GitHub token",
		"github_pat_" + x(82):         "a GitHub token",
		"glpat-" + x(20):              "a GitLab token",
		`key: "sk-ant-api03-` + x(90): "an Anthropic API key",
		"sk-proj-" + x(48):            "an OpenAI or OpenRouter API key",
		"sk-or-v1-" + x(64):           "an OpenAI or OpenRouter API key",
		"AIza" + x(35):                "a Google API key",
		"xoxb-123456-" + x(24):        "a Slack token",
		"sk_live_" + x(24):            "a Stripe live key",

		"":                                    "",
		"-----BEGIN PUBLIC KEY-----":          "",
		"sk-ant-...":                          "",
		"Set ANTHROPIC_API_KEY first.":        "",
		"task-" + x(48):                       "",
		"sk_test_" + x(24):                    "",
		strings.Repeat("0123456789abcdef", 4): "", // a commit
	} {
		if got := FindSecret(text); got != want {
			t.Errorf("FindSecret(%q) = %q, want %q", text, got, want)
		}
	}
}
