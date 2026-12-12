package clitest

import (
	"fmt"
	"strings"
)

// The credential corpus: what githints must refuse to store and redact from
// diffs (Credentials), and ordinary text that must pass (NotCredentials).
// internal/secrets checks every pattern against it, and the recorder and
// notes check that each write path refuses or accepts the same samples. A new
// pattern gets a sample here; a false positive or a miss found in the wild
// gets one too.
//
// The samples are assembled at run time from a low-entropy filler, so this
// file holds nothing a push-protection scanner would take for a live key.

// fill returns n characters of a repeating alphanumeric pattern.
func fill(n int) string { return strings.Repeat("a1B2", n/4+1)[:n] }

// Credential is one credential shape, named for test output.
type Credential struct{ Name, Value string }

// Credentials returns one sample of every credential shape githints knows.
func Credentials() []Credential {
	return []Credential{
		{"aws access key", "AK" + "IA" + strings.ToUpper(fill(16))},
		{"aws temporary key", "AS" + "IA" + strings.ToUpper(fill(16))},
		{"github classic", "gh" + "p_" + fill(36)},
		{"github app installation", "gh" + "s_" + fill(36)},
		{"github fine-grained", "github" + "_pat_" + fill(22) + "_" + fill(59)},
		{"gitlab", "gl" + "pat-" + fill(20)},
		{"npm", "np" + "m_" + fill(36)},
		{"slack bot", "xo" + "xb-" + "1234567890-" + fill(24)},
		{"slack app-level", "xa" + "pp-1-" + "A0123456789-" + fill(40)},
		{"anthropic", "sk-" + "ant-" + "api03-" + fill(40)},
		{"openai project", "sk-" + "proj-" + fill(48)},
		{"openai service account", "sk-" + "svcacct-" + fill(48)},
		{"openai admin", "sk-" + "admin-" + fill(48)},
		{"openai legacy", "sk-" + fill(20) + "T3Blbk" + "FJ" + fill(20)},
		{"google", "AI" + "za" + fill(35)},
		{"stripe secret", "sk" + "_live_" + fill(24)},
		{"stripe restricted", "rk" + "_live_" + fill(24)},
		{"pem", "-----BEGIN " + "PRIVATE KEY-----"},
		{"pem rsa", "-----BEGIN RSA " + "PRIVATE KEY-----"},
		{"openssh", "-----BEGIN OPENSSH " + "PRIVATE KEY-----"},
		{"pem encrypted", "-----BEGIN ENCRYPTED " + "PRIVATE KEY-----"},
		{"pgp", "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----"},
		{"jwt", "ey" + "J" + fill(16) + ".ey" + "J" + fill(24) + "." + fill(20)},
	}
}

// CredentialContexts are the ways a key turns up in a line: bare, assigned,
// quoted, in JSON, a header, a URL, after an underscore. Each takes the value
// through %s.
var CredentialContexts = []string{
	"%s",
	"leaked %s here",
	"API_KEY=%s",
	"export TOKEN='%s'",
	`{"token": "%s"}`,
	"Authorization: Bearer %s",
	"https://example.com/hook?key=%s&x=1",
	"GITHUB_TOKEN_%s",
	"(%s)",
	"\t%s,",
}

// InContexts returns value placed in every one of CredentialContexts.
func InContexts(value string) []string {
	out := make([]string, len(CredentialContexts))
	for i, c := range CredentialContexts {
		out[i] = fmt.Sprintf(c, value)
	}
	return out
}

// NotCredentials returns ordinary text a summary, a note or a diff line
// carries, which must not be taken for a credential. A false positive refuses
// a legitimate record and, with GITHINTS_SECRET_BLOCK=1, stops a commit.
func NotCredentials() []string {
	return []string{
		// A prefix inside a longer identifier: each of these matched before
		// patterns were anchored at a word edge.
		"Renamed task_live_" + "updatesEnabledForAllUsers to liveUpdates",
		"framework_live_" + "previewComponentRegistry moved to its own file",
		"Added the task-ant-" + "colony-optimization-solver package",
		"CSS: disk-proj-" + strings.Repeat("panel-", 8),
		"laughs_" + fill(36),
		"base64 blob xAK" + "IA" + strings.Repeat("Q", 16) + "zz",
		// A prefix on its own, or too short to be a key.
		"switched to sk-learn for the classifier",
		"renamed the sk-something-long-css-class-name",
		"AIza prefix check added",
		"xoxo goodbye",
		"github_pat_ prefix documented",
		"placeholder gh" + "p_XXXX in the README",
		"sk" + "_test_" + fill(24) + " is Stripe's test mode",
		"npm_config_cache is set in CI",
		"glpat- tokens expire after a year",
		"ey" + "J alone is just base64 for a brace and a quote",
		// Public material and ordinary identifiers.
		"-----BEGIN PUBLIC KEY-----",
		"-----BEGIN CERTIFICATE-----",
		"-----BEGIN OPENSSH PUBLIC KEY-----",
		"commit 9f2c3a1b4d5e6f708192a3b4c5d6e7f8091a2b3c",
		"sha256 " + strings.Repeat("ab12", 16),
		"uuid 123e4567-e89b-12d3-a456-426614174000",
		"func (s *Store) InsertSigned(c Change, sign func(Change) (string, error)) error",
		"Replaced the linear scan in FindUser with a map lookup",
	}
}
