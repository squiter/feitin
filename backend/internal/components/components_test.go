package components_test

import (
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/models"
)

func TestInvalidAndroidCertificatePreservesWebPasskeys(t *testing.T) {
	t.Setenv("FEITIN_PUBLIC_URL", "https://feitin.example.com")
	t.Setenv("FEITIN_AUTH_SECRET", "test-secret-only-for-config-validation")
	t.Setenv("FEITIN_ANDROID_SHA256_CERT_FINGERPRINT", "invalid")
	cfg, err := components.LoadConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := components.NewPasskeyService(cfg.PublicURL, cfg.AndroidSHA256CertFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if origins := svc.WebAuthn().Config.RPOrigins; len(origins) != 1 || origins[0] != cfg.PublicURL {
		t.Fatalf("unexpected passkey origins: %v", origins)
	}
}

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

func TestSyncBrokerIsolatesNonHouseholdSubscribers(t *testing.T) {
	t.Parallel()

	broker := components.NewSyncBroker()
	chHousehold, unsubH := broker.Subscribe("u-collab", models.AccountScopeHousehold)
	defer unsubH()
	chIsolated, unsubI := broker.Subscribe("u-guest", models.AccountScopeIsolated)
	defer unsubI()

	broker.Publish(components.SyncEvent{
		Cursor:      42,
		Visibility:  models.ProjectVisibilityShared,
		OwnerUserID: "u-admin",
	})

	select {
	case ev := <-chHousehold:
		if ev.Cursor != 42 {
			t.Fatalf("household cursor = %d, want 42", ev.Cursor)
		}
	default:
		t.Fatal("household collaborator should receive shared sync event")
	}

	select {
	case ev := <-chIsolated:
		t.Fatalf("isolated account must not receive household shared sync event, got %+v", ev)
	default:
	}

	// Isolated user still receives events for their own personal mutations.
	broker.Publish(components.SyncEvent{
		Cursor:      43,
		Visibility:  models.ProjectVisibilityPersonal,
		OwnerUserID: "u-guest",
	})
	select {
	case ev := <-chIsolated:
		if ev.Cursor != 43 {
			t.Fatalf("isolated own cursor = %d, want 43", ev.Cursor)
		}
	default:
		t.Fatal("isolated user should receive own personal sync events")
	}
}
