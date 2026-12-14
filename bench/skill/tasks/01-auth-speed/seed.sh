mkdir -p auth
cat >auth/token.go <<'GO'
package auth

import "errors"

// ErrInvalid is returned for a token the auth service does not accept.
var ErrInvalid = errors.New("invalid token")

// Service is the remote auth service. Each call takes about 30 ms.
type Service interface {
	Lookup(token string) (user string, ok bool)
}

// Validator checks bearer tokens.
type Validator struct{ svc Service }

// New returns a Validator backed by svc.
func New(svc Service) *Validator { return &Validator{svc: svc} }

// Validate returns the user a bearer token belongs to.
func (v *Validator) Validate(token string) (string, error) {
	user, ok := v.svc.Lookup(token)
	if !ok {
		return "", ErrInvalid
	}
	return user, nil
}
GO
rec auth/token.go "Validator checks each bearer token with the auth service" "Tokens are opaque and only the auth service can say whether one is valid"
commit "auth: validate tokens with the auth service"
cat >auth/token.go <<'GO'
package auth

import (
	"errors"
	"sync"
	"time"
)

var ErrInvalid = errors.New("invalid token")

type Service interface {
	Lookup(token string) (user string, ok bool)
}

type entry struct {
	user    string
	expires time.Time
}

type Validator struct {
	svc   Service
	cache sync.Map
}

func New(svc Service) *Validator { return &Validator{svc: svc} }

func (v *Validator) Validate(token string) (string, error) {
	if e, ok := v.cache.Load(token); ok && time.Now().Before(e.(entry).expires) {
		return e.(entry).user, nil
	}
	user, ok := v.svc.Lookup(token)
	if !ok {
		return "", ErrInvalid
	}
	v.cache.Store(token, entry{user, time.Now().Add(5 * time.Minute)})
	return user, nil
}
GO
rec auth/token.go "Cache validated tokens in the Validator for five minutes" "Profiling showed Lookup was 40% of /checkout latency"
commit "auth: cache validated tokens"
outcome auth/token.go failed "A revoked token kept working for up to five minutes: the cache never asks the service again, so logout and account suspension did not take effect. Any cache of Lookup's answer has this problem; it was reverted."
git revert --no-edit HEAD >/dev/null 2>&1
