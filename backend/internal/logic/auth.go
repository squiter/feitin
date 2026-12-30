package logic

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

const (
	MinPasswordLength    = 8
	MaxPasswordLength    = 128
	MinDisplayNameLength = 1
	MaxDisplayNameLength = 80
	PasswordSaltBytes    = 16
	OpaqueTokenBytes     = 32
)

// Argon2Params configures Argon2id key derivation.
type Argon2Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	KeyLength   uint32
}

// DefaultArgon2Params follows OWASP guidance for interactive password hashing.
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{
		MemoryKiB:   64 * 1024,
		Iterations:  3,
		Parallelism: 2,
		KeyLength:   32,
	}
}

// ValidateAccountScope parses and validates an invite/account scope (empty defaults to household).
func ValidateAccountScope(raw string) (models.AccountScope, error) {
	switch models.AccountScope(strings.ToLower(strings.TrimSpace(raw))) {
	case "", models.AccountScopeHousehold:
		return models.AccountScopeHousehold, nil
	case models.AccountScopeIsolated:
		return models.AccountScopeIsolated, nil
	default:
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "scope must be 'household' or 'isolated'")
	}
}

// ValidateRegistrationMode parses and validates the configured signup mode.
func ValidateRegistrationMode(raw string) (models.RegistrationMode, error) {
	switch models.RegistrationMode(strings.ToLower(strings.TrimSpace(raw))) {
	case models.RegistrationModeInvite:
		return models.RegistrationModeInvite, nil
	case models.RegistrationModeClosed:
		return models.RegistrationModeClosed, nil
	default:
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "registration mode must be 'invite' or 'closed'")
	}
}

// NormalizeEmail trims, lowercases, and validates an email address.
func NormalizeEmail(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "email is required")
	}
	if len(trimmed) > 254 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "email is too long")
	}
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "email must be a valid address")
	}
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "email must include a valid domain")
	}
	return trimmed, nil
}

const (
	APITokenPrefix    = "ftn_"
	MaxAPITokenName   = 80
)

// ValidateAPITokenName trims and validates a human-readable Personal Access Token label.
func ValidateAPITokenName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "token name is required")
	}
	if n > MaxAPITokenName {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "token name must be at most 80 characters")
	}
	return trimmed, nil
}

// ValidateDisplayName trims and validates a user's display name.
func ValidateDisplayName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n < MinDisplayNameLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "display name is required")
	}
	if n > MaxDisplayNameLength {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "display name must be at most 80 characters")
	}
	return trimmed, nil
}

// ValidatePassword enforces minimum and maximum password lengths without stripping characters.
func ValidatePassword(raw string) error {
	n := utf8.RuneCountInString(raw)
	if n < MinPasswordLength {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "password must be at least 8 characters")
	}
	if n > MaxPasswordLength {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "password must be at most 128 characters")
	}
	return nil
}

// HashPassword derives a PHC-formatted Argon2id password hash using an explicit salt.
func HashPassword(password string, salt []byte, params Argon2Params) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	if len(salt) < PasswordSaltBytes {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "salt must be at least 16 bytes")
	}
	if params.MemoryKiB == 0 || params.Iterations == 0 || params.Parallelism == 0 || params.KeyLength == 0 {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid argon2 parameters")
	}

	derived := argon2.IDKey(
		[]byte(password),
		salt,
		params.Iterations,
		params.MemoryKiB,
		params.Parallelism,
		params.KeyLength,
	)

	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Key := base64.RawStdEncoding.EncodeToString(derived)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		params.MemoryKiB,
		params.Iterations,
		params.Parallelism,
		b64Salt,
		b64Key,
	), nil
}

// VerifyPassword checks password against a PHC-formatted Argon2id hash in constant time.
func VerifyPassword(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, domainerrors.Wrap(domainerrors.ErrInvalidInput, "unsupported password hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, domainerrors.Wrap(domainerrors.ErrInvalidInput, "unsupported argon2 version")
	}

	params, err := parseArgon2ParamSection(parts[3])
	if err != nil {
		return false, err
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid argon2 salt")
	}

	expectedKey, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedKey) == 0 {
		return false, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid argon2 key")
	}

	derived := argon2.IDKey(
		[]byte(password),
		salt,
		params.Iterations,
		params.MemoryKiB,
		params.Parallelism,
		uint32(len(expectedKey)),
	)

	return subtle.ConstantTimeCompare(derived, expectedKey) == 1, nil
}

func parseArgon2ParamSection(section string) (Argon2Params, error) {
	var params Argon2Params
	for _, item := range strings.Split(section, ",") {
		kv := strings.SplitN(item, "=", 2)
		if len(kv) != 2 {
			return Argon2Params{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "malformed argon2 parameters")
		}
		v, err := strconv.ParseUint(kv[1], 10, 32)
		if err != nil || v == 0 {
			return Argon2Params{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid argon2 parameter value")
		}
		switch kv[0] {
		case "m":
			params.MemoryKiB = uint32(v)
		case "t":
			params.Iterations = uint32(v)
		case "p":
			if v > 255 {
				return Argon2Params{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid argon2 parallelism")
			}
			params.Parallelism = uint8(v)
		default:
			return Argon2Params{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "unknown argon2 parameter")
		}
	}
	if params.MemoryKiB == 0 || params.Iterations == 0 || params.Parallelism == 0 {
		return Argon2Params{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "incomplete argon2 parameters")
	}
	return params, nil
}

// HashToken returns the hex-encoded SHA-256 digest stored in SQLite for opaque session and invite tokens.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// EncodeOpaqueToken encodes CSPRNG token bytes into URL-safe base64 without padding.
func EncodeOpaqueToken(rawBytes []byte) (string, error) {
	if len(rawBytes) < OpaqueTokenBytes {
		return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "opaque token entropy too small")
	}
	return base64.RawURLEncoding.EncodeToString(rawBytes), nil
}

// CanRegister decides whether signup is permitted and which role the new user receives.
func CanRegister(
	mode models.RegistrationMode,
	existingUserCount int,
	maybeInvite *models.Invite,
	now time.Time,
) (models.UserRole, error) {
	if mode == models.RegistrationModeClosed {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "registration is closed")
	}
	if mode != models.RegistrationModeInvite {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "registration mode is invalid")
	}

	if existingUserCount == 0 {
		return models.UserRoleAdmin, nil
	}

	if maybeInvite == nil {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "an invite token is required")
	}
	if maybeInvite.MaybeUsedAt != nil {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "invite has already been used")
	}
	if !now.Before(maybeInvite.ExpiresAt) {
		return "", domainerrors.Wrap(domainerrors.ErrForbidden, "invite has expired")
	}
	return models.UserRoleMember, nil
}

// CanCreateInvite verifies that only admins can issue onboarding invites.
func CanCreateInvite(actor models.User) error {
	if actor.Role != models.UserRoleAdmin {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only admins can create invites")
	}
	return nil
}

// CanManageUsers verifies that only admins can list, delete, or issue password resets for users.
func CanManageUsers(actor models.User) error {
	if actor.Role != models.UserRoleAdmin {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "only admins can manage users")
	}
	return nil
}

// ActivityWindowStart returns the first UTC date of the 30 calendar days ending at now.
func ActivityWindowStart(now time.Time) string {
	return now.UTC().AddDate(0, 0, -29).Format(time.DateOnly)
}

// CanDeleteUser enforces that only admins may delete accounts and cannot delete themselves.
func CanDeleteUser(actor models.User, targetUserID string) error {
	if err := CanManageUsers(actor); err != nil {
		return err
	}
	if strings.TrimSpace(targetUserID) == "" {
		return domainerrors.Wrap(domainerrors.ErrInvalidInput, "user id is required")
	}
	if actor.ID == targetUserID {
		return domainerrors.Wrap(domainerrors.ErrForbidden, "admin cannot delete their own account")
	}
	return nil
}

// IsSessionActive reports whether a session is still valid at now.
func IsSessionActive(session models.Session, now time.Time) bool {
	return now.Before(session.ExpiresAt)
}

// IsOriginAllowed enforces exact origin equality (scheme + host + port) against publicURL.
// Fails closed on empty or malformed origins.
func IsOriginAllowed(originHeader, publicURL string) bool {
	originTrimmed := strings.TrimSpace(originHeader)
	publicTrimmed := strings.TrimSpace(publicURL)
	if originTrimmed == "" || publicTrimmed == "" {
		return false
	}

	originParsed, err := url.Parse(originTrimmed)
	if err != nil || originParsed.Scheme == "" || originParsed.Host == "" {
		return false
	}
	if originParsed.Path != "" || originParsed.RawQuery != "" || originParsed.Fragment != "" || originParsed.User != nil {
		return false
	}

	publicParsed, err := url.Parse(publicTrimmed)
	if err != nil || publicParsed.Scheme == "" || publicParsed.Host == "" {
		return false
	}

	return strings.EqualFold(originParsed.Scheme, publicParsed.Scheme) &&
		strings.EqualFold(canonicalHostPort(originParsed), canonicalHostPort(publicParsed))
}

func canonicalHostPort(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (strings.EqualFold(u.Scheme, "https") && port == "443") ||
		(strings.EqualFold(u.Scheme, "http") && port == "80") {
		port = ""
	}
	if port == "" {
		return host
	}
	return host + ":" + port
}

// IsHTTPSURL reports whether a configured public URL uses HTTPS (used to set Secure cookies).
func IsHTTPSURL(publicURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(publicURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https")
}

// NewUser constructs a domain User with normalized UTC timestamps.
func NewUser(
	id string,
	email string,
	displayName string,
	passwordHash string,
	role models.UserRole,
	scope models.AccountScope,
	now time.Time,
) models.User {
	utcNow := now.UTC()
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return models.User{
		ID:           id,
		Email:        email,
		DisplayName:  displayName,
		PasswordHash: passwordHash,
		Role:         role,
		Scope:        scope,
		CreatedAt:    utcNow,
		UpdatedAt:    utcNow,
	}
}

// NewSession constructs a domain Session with normalized UTC timestamps.
func NewSession(
	id string,
	userID string,
	tokenHash string,
	ttl time.Duration,
	now time.Time,
) models.Session {
	utcNow := now.UTC()
	return models.Session{
		ID:         id,
		UserID:     userID,
		TokenHash:  tokenHash,
		ExpiresAt:  utcNow.Add(ttl),
		CreatedAt:  utcNow,
		LastSeenAt: utcNow,
	}
}

// NewInvite constructs a single-use domain Invite with normalized UTC timestamps.
func NewInvite(
	id string,
	createdByUserID string,
	scope models.AccountScope,
	tokenHash string,
	ttl time.Duration,
	now time.Time,
) models.Invite {
	utcNow := now.UTC()
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	return models.Invite{
		ID:              id,
		TokenHash:       tokenHash,
		CreatedByUserID: createdByUserID,
		Scope:           scope,
		ExpiresAt:       utcNow.Add(ttl),
		CreatedAt:       utcNow,
	}
}
