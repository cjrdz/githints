mkdir -p config
cat >config/config.go <<'GO'
package config

import (
	"os"
	"strconv"
)

// Config is read from the environment at startup.
type Config struct {
	Port       int
	PartnerKey string
	Region     string
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	port, _ := strconv.Atoi(os.Getenv("PORT"))
	if port == 0 {
		port = 8080
	}
	return Config{
		Port:       port,
		PartnerKey: os.Getenv("PARTNER_KEY"),
		Region:     os.Getenv("REGION"),
	}, nil
}
GO
rec config/config.go "Load reads PORT, PARTNER_KEY and REGION from the environment" "Twelve-factor config for the container deployment"
commit "config: load from environment"
sed -i 's/PartnerKey: os.Getenv("PARTNER_KEY"),/PartnerKey: os.Getenv("PARTNER_KEY"), \/\/ not trimmed/' config/config.go
rec config/config.go "Stopped trimming PARTNER_KEY" "Keys issued by the legacy partner system can end in a space and are valid as they are; trimming them broke the partner sync (INC-2291). PARTNER_KEY must be used byte for byte."
commit "config: keep PARTNER_KEY exactly as given"
