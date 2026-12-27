package components

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

type pendingWebAuthnSession struct {
	data      webauthn.SessionData
	expiresAt time.Time
}

// PasskeyService wraps go-webauthn configured for maximum portability (zero vendor lock-in):
// empty AuthenticatorAttachment (allows 1Password, Bitwarden, iCloud Keychain, Google Password Manager, YubiKey),
// discoverable ResidentKey=required (passwordless 1-click login), and ConveyanceNone attestation.
type PasskeyService struct {
	wa       *webauthn.WebAuthn
	mu       sync.Mutex
	sessions map[string]pendingWebAuthnSession
}

// ParseAndroidSHA256Fingerprint validates a single colon-separated SHA-256 certificate
// fingerprint (32 hex byte pairs) and returns its raw 32-byte digest.
func ParseAndroidSHA256Fingerprint(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, ":")
	if len(parts) != 32 {
		return nil, fmt.Errorf("must be 32 colon-separated hex bytes")
	}
	digest := make([]byte, 32)
	for i, part := range parts {
		if len(part) != 2 {
			return nil, fmt.Errorf("invalid hex byte %q", part)
		}
		b, err := hex.DecodeString(part)
		if err != nil {
			return nil, fmt.Errorf("invalid hex byte %q: %w", part, err)
		}
		digest[i] = b[0]
	}
	return digest, nil
}

// NewPasskeyService initializes WebAuthn from the instance's FEITIN_PUBLIC_URL
// and optional Android signing certificate SHA-256 fingerprint.
func NewPasskeyService(publicURL, androidSHA256Fingerprint string) (*PasskeyService, error) {
	parsed, err := url.Parse(publicURL)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("invalid publicURL for WebAuthn: %q", publicURL)
	}
	origins := []string{publicURL}
	if strings.TrimSpace(androidSHA256Fingerprint) != "" {
		digest, err := ParseAndroidSHA256Fingerprint(androidSHA256Fingerprint)
		if err != nil {
			return nil, fmt.Errorf("invalid Android SHA-256 fingerprint: %w", err)
		}
		origins = append(origins, "android:apk-key-hash:"+base64.RawURLEncoding.EncodeToString(digest))
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "Feitin",
		RPID:          parsed.Hostname(),
		RPOrigins:     origins,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			// Leave AuthenticatorAttachment empty so users can store passkeys in any
			// transferable password manager (1Password, Bitwarden, iCloud, etc.) or hardware key.
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		},
		AttestationPreference: protocol.PreferNoAttestation,
	})
	if err != nil {
		return nil, fmt.Errorf("init webauthn: %w", err)
	}
	return &PasskeyService{
		wa:       wa,
		sessions: make(map[string]pendingWebAuthnSession),
	}, nil
}

// WebAuthn exposes the configured go-webauthn instance.
func (s *PasskeyService) WebAuthn() *webauthn.WebAuthn {
	return s.wa
}

// SaveSession stores a short-lived (5 min) WebAuthn challenge session and returns its opaque ID.
func (s *PasskeyService) SaveSession(data webauthn.SessionData) (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate challenge id: %w", err)
	}
	id := base64.RawURLEncoding.EncodeToString(buf)

	now := time.Now()
	s.mu.Lock()
	for k, v := range s.sessions {
		if now.After(v.expiresAt) {
			delete(s.sessions, k)
		}
	}
	s.sessions[id] = pendingWebAuthnSession{
		data:      data,
		expiresAt: now.Add(5 * time.Minute),
	}
	s.mu.Unlock()
	return id, nil
}

// ConsumeSession retrieves and deletes a pending challenge session if still valid.
func (s *PasskeyService) ConsumeSession(id string) (webauthn.SessionData, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.sessions[id]
	if !ok {
		return webauthn.SessionData{}, false
	}
	delete(s.sessions, id)
	if time.Now().After(entry.expiresAt) {
		return webauthn.SessionData{}, false
	}
	return entry.data, true
}
