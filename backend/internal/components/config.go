package components

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

const (
	DefaultAddr             = ":8080"
	DefaultDBPath           = "/data/feitin.db"
	DefaultSessionTTL       = 30 * 24 * time.Hour
	DefaultInviteTTL        = 7 * 24 * time.Hour
	DefaultAuthRateLimit    = 10
	DefaultAuthRateWindow   = time.Minute
	MinAuthSecretByteLength = 32
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	Addr                         string
	PublicURL                    string
	DBPath                       string
	WebDistDir                   string
	AuthSecret                   string
	VAPIDSubject                 string
	VAPIDPublicKey               string
	VAPIDPrivateKey              string
	AppleAppID                   string
	AndroidSHA256CertFingerprint string
	RegistrationMode             models.RegistrationMode
	SessionTTL                   time.Duration
	InviteTTL                    time.Duration
	AuthRateLimit                int
	AuthRateWindow               time.Duration
	Argon2Params                 logic.Argon2Params
}

// LoadConfigFromEnv reads and validates configuration from process environment variables.
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		Addr:                         envOrDefault("FEITIN_ADDR", DefaultAddr),
		PublicURL:                    strings.TrimSpace(os.Getenv("FEITIN_PUBLIC_URL")),
		DBPath:                       envOrDefault("FEITIN_DB_PATH", DefaultDBPath),
		WebDistDir:                   strings.TrimSpace(os.Getenv("FEITIN_WEB_DIR")),
		AuthSecret:                   strings.TrimSpace(os.Getenv("FEITIN_AUTH_SECRET")),
		VAPIDSubject:                 strings.TrimSpace(os.Getenv("FEITIN_VAPID_SUBJECT")),
		VAPIDPublicKey:               strings.TrimSpace(os.Getenv("FEITIN_VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:              strings.TrimSpace(os.Getenv("FEITIN_VAPID_PRIVATE_KEY")),
		AppleAppID:                   strings.TrimSpace(os.Getenv("FEITIN_APPLE_APP_ID")),
		AndroidSHA256CertFingerprint: strings.TrimSpace(os.Getenv("FEITIN_ANDROID_SHA256_CERT_FINGERPRINT")),
		SessionTTL:                   DefaultSessionTTL,
		InviteTTL:                    DefaultInviteTTL,
		AuthRateLimit:                DefaultAuthRateLimit,
		AuthRateWindow:               DefaultAuthRateWindow,
		Argon2Params:                 logic.DefaultArgon2Params(),
	}

	rawMode := envOrDefault("FEITIN_REGISTRATION_MODE", string(models.RegistrationModeInvite))
	mode, err := logic.ValidateRegistrationMode(rawMode)
	if err != nil {
		return Config{}, fmt.Errorf("FEITIN_REGISTRATION_MODE: %w", err)
	}
	cfg.RegistrationMode = mode

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	if cfg.AndroidSHA256CertFingerprint != "" {
		if _, err := ParseAndroidSHA256Fingerprint(cfg.AndroidSHA256CertFingerprint); err != nil {
			slog.Warn("invalid FEITIN_ANDROID_SHA256_CERT_FINGERPRINT; Android credential association disabled")
			cfg.AndroidSHA256CertFingerprint = ""
		}
	}
	return cfg, nil
}

// Validate checks required runtime configuration invariants.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Addr) == "" {
		return fmt.Errorf("FEITIN_ADDR must not be empty")
	}
	if strings.TrimSpace(c.PublicURL) == "" {
		return fmt.Errorf("FEITIN_PUBLIC_URL is required")
	}
	parsed, err := url.Parse(c.PublicURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("FEITIN_PUBLIC_URL must be a valid http(s) URL")
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return fmt.Errorf("FEITIN_DB_PATH must not be empty")
	}
	if len(c.AuthSecret) < MinAuthSecretByteLength {
		return fmt.Errorf("FEITIN_AUTH_SECRET must be at least %d characters", MinAuthSecretByteLength)
	}
	if c.AuthSecret == "replace-with-32-byte-random-hex" {
		return fmt.Errorf("FEITIN_AUTH_SECRET must not use the placeholder value")
	}
	if c.SessionTTL <= 0 {
		return fmt.Errorf("SessionTTL must be positive")
	}
	if c.InviteTTL <= 0 {
		return fmt.Errorf("InviteTTL must be positive")
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}
