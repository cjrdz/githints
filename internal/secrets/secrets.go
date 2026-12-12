// Package secrets holds the one canonical list of credential shapes githints
// recognizes, and the diff redaction built on it. Two independent controls
// consume the list: recorder refuses to persist a summary that matches, and
// ScrubDiff redacts matching lines before a diff is handed to an agent. The
// list used to be duplicated in two packages and drifting silently was only a
// matter of time.
//
// The list is deliberately short — well-known shapes with a fixed, distinctive
// prefix, chosen so a match is almost never an ordinary word or identifier.
// False positives block legitimate summaries, so this is a defense-in-depth
// backstop, not a substitute for proper secret management.
package secrets

import "regexp"

// notInWord is the left edge of a prefixed credential: the start of the text
// or a character that cannot continue a word. Without it the prefix matched
// inside ordinary identifiers: "task_live_..." read as a Stripe key
// ("sk_live_"), "task-ant-colony-..." as an Anthropic key, "laughs_..." as a
// GitHub token. An underscore is allowed before it, as in "TOKEN_ghp_...".
const notInWord = `(?:^|[^A-Za-z0-9])`

// ValuePatterns are credential shapes recognized anywhere in a line of text.
// Each sample in clitest.Credentials must match one, every pattern must be
// matched by a sample, and nothing in clitest.NotCredentials may match.
var ValuePatterns = []*regexp.Regexp{
	regexp.MustCompile(notInWord + `(?:AKIA|ASIA)[0-9A-Z]{16}`),                    // AWS access key id, long-term or temporary
	regexp.MustCompile(notInWord + `gh[pousr]_[A-Za-z0-9]{36}`),                    // GitHub PAT / OAuth / user-to-server / server-to-server / refresh
	regexp.MustCompile(notInWord + `github_pat_[A-Za-z0-9_]{80,}`),                 // GitHub fine-grained PAT
	regexp.MustCompile(notInWord + `glpat-[A-Za-z0-9_-]{20,}`),                     // GitLab personal access token
	regexp.MustCompile(notInWord + `npm_[A-Za-z0-9]{36}`),                          // npm access token
	regexp.MustCompile(notInWord + `xox[abprs]-[A-Za-z0-9-]{10,}`),                 // Slack bot / user / app tokens
	regexp.MustCompile(notInWord + `xapp-[0-9]+-[A-Za-z0-9-]{10,}`),                // Slack app-level token
	regexp.MustCompile(notInWord + `sk-ant-[A-Za-z0-9_-]{20,}`),                    // Anthropic API key
	regexp.MustCompile(notInWord + `sk-(?:proj|svcacct|admin)-[A-Za-z0-9_-]{40,}`), // OpenAI project, service-account and admin keys
	regexp.MustCompile(notInWord + `sk-[A-Za-z0-9]{20}T3BlbkFJ`),                   // OpenAI legacy key (embeds base64 "OpenAI")
	regexp.MustCompile(notInWord + `AIza[0-9A-Za-z_-]{35}`),                        // Google API key
	regexp.MustCompile(notInWord + `[rs]k_live_[0-9A-Za-z]{24,}`),                  // Stripe live secret / restricted key
	regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA |ENCRYPTED )?PRIVATE KEY-----`),
	regexp.MustCompile(`-----BEGIN PGP PRIVATE KEY BLOCK-----`),
	regexp.MustCompile(notInWord + `eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.`), // JWT header.payload.
}

// Scan reports the first matching pattern's source, or ("", false) when text
// matches nothing.
func Scan(text string) (pattern string, matched bool) {
	for _, p := range ValuePatterns {
		if p.MatchString(text) {
			return p.String(), true
		}
	}
	return "", false
}
