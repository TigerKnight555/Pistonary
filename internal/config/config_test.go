package config

import "testing"

func TestFromEnvDefaults(t *testing.T) {
	c := FromEnv(func(string) string { return "" })
	if c.Addr != ":8080" || c.DataDir != "./data" || !c.AllowSignup || c.SecureCookies {
		t.Fatalf("unerwartete Defaults: %+v", c)
	}
}

func TestFromEnvOverrides(t *testing.T) {
	env := map[string]string{
		"PISTONARY_ADDR":           ":9000",
		"PISTONARY_DATA_DIR":       "/data",
		"PISTONARY_ALLOW_SIGNUP":   "false",
		"PISTONARY_SECURE_COOKIES": "TRUE",
	}
	c := FromEnv(func(k string) string { return env[k] })
	if c.Addr != ":9000" || c.DataDir != "/data" || c.AllowSignup || !c.SecureCookies {
		t.Fatalf("Overrides nicht übernommen: %+v", c)
	}
}
