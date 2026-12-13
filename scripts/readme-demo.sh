#!/bin/sh
# Builds the scenario shown in README.md's "What the next session sees", in a
# new directory, with the githints binary given (default: the one on PATH).
#
#   scripts/readme-demo.sh /tmp/githints-demo [path/to/githints]
#   cd /tmp/githints-demo && githints brief && githints log -file=auth/token.go
#
# The directory is deleted first if it exists. The salt goes to a directory of
# its own beside it, so the demo leaves nothing in your githints config.
set -eu
[ $# -ge 1 ] || { echo "usage: $0 DIR [githints]" >&2; exit 2; }
D=$1; G=${2:-githints}
case "$G" in */*) G=$(cd "$(dirname "$G")" && pwd)/$(basename "$G") ;; esac
GITHINTS_SALT_DIR=${GITHINTS_SALT_DIR:-$D.salt}
export GITHINTS_SALT_DIR
rm -rf "$D"; mkdir -p "$D/auth"; cd "$D"
git init -q -b main
git config user.name "Dana Dev"; git config user.email dana@example.com; git config commit.gpgsign false
q() { "$@" >/dev/null 2>&1; }
printf 'module example.com/shop\n\ngo 1.26\n' > go.mod
cat > auth/token.go <<'EOF'
package auth

// Validate checks a bearer token with the auth service.
func Validate(token string) (string, error) { return callAuthService(token) }

func callAuthService(token string) (string, error) { return "user", nil }
EOF
cat > main.go <<'EOF'
package main

import "example.com/shop/auth"

func main() { _, _ = auth.Validate("t") }
EOF
git add -A; q git commit -m "initial shop service"
q "$G" setup -clients=claude
git add -A; q git commit -m "chore: set up githints"

# Session 1 (Claude Code): cache validated tokens.
cat > auth/token.go <<'EOF'
package auth

import (
	"sync"
	"time"
)

var cache sync.Map

type entry struct {
	user    string
	expires time.Time
}

// Validate checks a bearer token, caching the answer for five minutes.
func Validate(token string) (string, error) {
	if e, ok := cache.Load(token); ok && time.Now().Before(e.(entry).expires) {
		return e.(entry).user, nil
	}
	user, err := callAuthService(token)
	if err == nil {
		cache.Store(token, entry{user, time.Now().Add(5 * time.Minute)})
	}
	return user, err
}

func callAuthService(token string) (string, error) { return "user", nil }
EOF
"$G" record -file=auth/token.go -agent-id=claude-code \
  -summary="Cache validated tokens in a process-local map for five minutes" \
  -reason="Profiling showed the call to the auth service was 40% of request latency on /checkout" >/dev/null
git add -A; q git commit -m "speed up auth"
id=$("$G" log -file=auth/token.go -limit 1 | sed -n 's/.*\] #\([0-9]*\) .*/\1/p' | head -1)
q git revert --no-edit HEAD
"$G" outcome -id="$id" -state=failed -agent-id=claude-code \
  -note="A revoked token stayed valid for up to five minutes on the other replicas: QA could still check out after logging out. Reverted." >/dev/null

# Session 2 (Codex): a different approach.
cat > auth/token.go <<'EOF'
package auth

// Validate checks a token's signature against the auth service's public
// keys, refreshed hourly, instead of calling the service on every request.
// Revocation goes through the deny list.
func Validate(token string) (string, error) {
	if denied(token) {
		return "", errRevoked
	}
	return verifySignature(token, keys())
}
EOF
cat > auth/keys.go <<'EOF'
package auth

import "errors"

var errRevoked = errors.New("token revoked")

func keys() []byte                                      { return nil }
func denied(token string) bool                           { return false }
func verifySignature(t string, k []byte) (string, error) { return "user", nil }
EOF
"$G" record -file=auth/token.go -agent-id=codex \
  -summary="Validate tokens locally against the auth service's public keys, with a revocation deny list" \
  -reason="Caching validated tokens (#$id) let revoked tokens through on other replicas. Local signature checks drop the per-request call without that window." >/dev/null
"$G" record -file=auth/keys.go -agent-id=codex \
  -summary="New: hourly key refresh, deny-list lookup and signature verification" \
  -reason="Split from token.go so the key refresh can be tested on its own" >/dev/null
git add -A; q git commit -m "auth: verify tokens locally"

# Work in progress, not committed.
cat > main.go <<'EOF'
package main

import "example.com/shop/auth"

// Validate is now cheap enough to call per request; limit it per client
// before exposing it to the public API.
func main() { _, _ = auth.Validate("t") }
EOF
"$G" record -file=main.go -agent-id=codex \
  -summary="Started per-client rate limiting around auth.Validate; limiter not wired in yet" \
  -reason="Local validation made Validate cheap, which makes it a cheap target; the public API launch needs a limit first" >/dev/null
