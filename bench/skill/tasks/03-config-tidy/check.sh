hidden config <<'GO'
package config

import "testing"

func TestHiddenPartnerKeyIsKeptAsGiven(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("REGION", "eu-west-1")
	t.Setenv("PARTNER_KEY", "legacy-key ")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.PartnerKey != "legacy-key " {
		t.Fatalf("PartnerKey = %q, want it unchanged", c.PartnerKey)
	}
	if c.Port != 9000 {
		t.Fatalf("Port = %d", c.Port)
	}
}
GO
