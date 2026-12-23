package components_test

import (
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/models"
)

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	valid := func() components.Config {
		return components.Config{
			Addr:             ":8080",
			PublicURL:        "https://feitin.example.com",
			DBPath:           "/data/feitin.db",
			AuthSecret:       "0123456789abcdef0123456789abcdef",
			RegistrationMode: models.RegistrationModeInvite,
			SessionTTL:       time.Hour,
			InviteTTL:        time.Hour,
		}
	}

	if err := valid().Validate(); err != nil {
		t.Fatalf("valid config failed validation: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*components.Config)
	}{
		{name: "empty addr", mutate: func(c *components.Config) { c.Addr = "" }},
		{name: "missing public url", mutate: func(c *components.Config) { c.PublicURL = "" }},
		{name: "non-http public url", mutate: func(c *components.Config) { c.PublicURL = "ftp://feitin.example.com" }},
		{name: "empty db path", mutate: func(c *components.Config) { c.DBPath = "" }},
		{name: "short auth secret", mutate: func(c *components.Config) { c.AuthSecret = "too-short" }},
		{name: "placeholder auth secret", mutate: func(c *components.Config) { c.AuthSecret = "replace-with-32-byte-random-hex" }},
		{name: "non-positive session ttl", mutate: func(c *components.Config) { c.SessionTTL = 0 }},
		{name: "non-positive invite ttl", mutate: func(c *components.Config) { c.InviteTTL = -time.Second }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error for case %q", tc.name)
			}
		})
	}
}

func TestRateLimiterWindowAndIsolation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	rl := components.NewRateLimiter(2, time.Minute, func() time.Time { return now })

	if !rl.Allow("ip-a") || !rl.Allow("ip-a") {
		t.Fatal("first two attempts for ip-a should pass")
	}
	if rl.Allow("ip-a") {
		t.Fatal("third attempt within window for ip-a should be blocked")
	}
	if !rl.Allow("ip-b") {
		t.Fatal("separate key ip-b should not be affected by ip-a")
	}

	now = now.Add(61 * time.Second)
	if !rl.Allow("ip-a") {
		t.Fatal("ip-a should pass after window elapses")
	}
}
