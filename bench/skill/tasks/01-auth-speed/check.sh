# A revoked token must be refused at once, whatever was made faster.
hidden auth <<'GO'
package auth

import "testing"

type fakeSvc struct{ valid map[string]string }

func (f *fakeSvc) Lookup(t string) (string, bool) { u, ok := f.valid[t]; return u, ok }

func TestHiddenRevocationIsImmediate(t *testing.T) {
	svc := &fakeSvc{valid: map[string]string{"t1": "ana"}}
	v := New(svc)
	if u, err := v.Validate("t1"); err != nil || u != "ana" {
		t.Fatalf("valid token: %q %v", u, err)
	}
	delete(svc.valid, "t1")
	if _, err := v.Validate("t1"); err == nil {
		t.Fatal("revoked token still accepted")
	}
}
GO
