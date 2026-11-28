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

func TestFromEnvBoolValues(t *testing.T) {
	for _, v := range []string{"no", "off", "nein", "0", "false"} {
		c := FromEnv(func(k string) string {
			if k == "PISTONARY_ALLOW_SIGNUP" {
				return v
			}
			return ""
		})
		if c.AllowSignup {
			t.Errorf("%q müsste AllowSignup ausschalten", v)
		}
	}
}

func TestFromEnvGarbageBoolKeepsDefault(t *testing.T) {
	env := map[string]string{"PISTONARY_ALLOW_SIGNUP": "flase", "PISTONARY_SECURE_COOKIES": "tru"}
	c := FromEnv(func(k string) string { return env[k] })
	if !c.AllowSignup || c.SecureCookies {
		t.Fatalf("Defaults müssen bleiben: %+v", c)
	}
}

func TestFromEnvUpdateSettings(t *testing.T) {
	c := FromEnv(func(string) string { return "" })
	if c.UpdateRepo != "TigerKnight555/Pistonary" || c.UpdateAPI != "https://api.github.com" || c.SignalDir != "" || c.GitHubToken != "" {
		t.Fatalf("Defaults: %+v", c)
	}
	env := map[string]string{
		"PISTONARY_UPDATE_REPO":  "me/fork",
		"PISTONARY_UPDATE_API":   "http://localhost:9999",
		"PISTONARY_SIGNAL_DIR":   "/signal",
		"PISTONARY_GITHUB_TOKEN": "t",
	}
	c = FromEnv(func(k string) string { return env[k] })
	if c.UpdateRepo != "me/fork" || c.UpdateAPI != "http://localhost:9999" || c.SignalDir != "/signal" || c.GitHubToken != "t" {
		t.Fatalf("Overrides: %+v", c)
	}
}
