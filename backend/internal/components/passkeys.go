package components

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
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

// NewPasskeyService initializes WebAuthn from the instance's FEITIN_PUBLIC_URL.
func NewPasskeyService(publicURL string) (*PasskeyService, error) {
	parsed, err := url.Parse(publicURL)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("invalid publicURL for WebAuthn: %q", publicURL)
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: "Feitin",
		RPID:          parsed.Hostname(),
		RPOrigins:     []string{publicURL},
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
