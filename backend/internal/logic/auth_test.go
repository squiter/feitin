package logic_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

func fastArgon2Params() logic.Argon2Params {
	return logic.Argon2Params{
		MemoryKiB:   8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		KeyLength:   32,
	}
}

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "trims and lowercases", input: "  Alice@Example.COM  ", want: "alice@example.com"},
		{name: "plus addressing allowed", input: "alice+home@example.org", want: "alice+home@example.org"},
		{name: "empty rejected", input: "   ", wantErr: domainerrors.ErrInvalidInput},
		{name: "missing domain dot rejected", input: "alice@localhost", wantErr: domainerrors.ErrInvalidInput},
		{name: "display name format rejected", input: "Alice <alice@example.com>", wantErr: domainerrors.ErrInvalidInput},
		{name: "missing at sign rejected", input: "alice.example.com", wantErr: domainerrors.ErrInvalidInput},
		{name: "over 254 chars rejected", input: strings.Repeat("a", 245) + "@example.com", wantErr: domainerrors.ErrInvalidInput},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := logic.NormalizeEmail(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("NormalizeEmail(%q) err = %v, want %v", tc.input, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeEmail(%q) unexpected err: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeEmail(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestValidateDisplayName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "trims surrounding whitespace", input: "  Alex  ", want: "Alex"},
		{name: "unicode accents allowed", input: "João Café", want: "João Café"},
		{name: "exact max runes allowed", input: strings.Repeat("é", 80), want: strings.Repeat("é", 80)},
		{name: "empty rejected", input: "   ", wantErr: domainerrors.ErrInvalidInput},
		{name: "too long rejected", input: strings.Repeat("a", 81), wantErr: domainerrors.ErrInvalidInput},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := logic.ValidateDisplayName(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("ValidateDisplayName(%q) err = %v, want %v", tc.input, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateDisplayName(%q) unexpected err: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ValidateDisplayName(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		wantErr error
	}{
		{name: "exact minimum length", input: "1234567890"},
		{name: "spaces preserved as characters", input: "correct horse battery staple"},
		{name: "exact maximum length", input: strings.Repeat("p", 128)},
		{name: "minimum length", input: "12345678"},
		{name: "too short", input: "1234567", wantErr: domainerrors.ErrInvalidInput},
		{name: "too long", input: strings.Repeat("p", 129), wantErr: domainerrors.ErrInvalidInput},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := logic.ValidatePassword(tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidatePassword err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	t.Parallel()

	salt := []byte("0123456789abcdef")
	hash, err := logic.HashPassword("correct-horse-battery", salt, fastArgon2Params())
	if err != nil {
		t.Fatalf("HashPassword unexpected err: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("HashPassword format unexpected: %s", hash)
	}

	ok, err := logic.VerifyPassword("correct-horse-battery", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword(valid) = (%v, %v), want (true, nil)", ok, err)
	}

	ok, err = logic.VerifyPassword("wrong-horse-battery", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword(wrong) = (%v, %v), want (false, nil)", ok, err)
	}

	badFormats := []string{
		"",
		"$bcrypt$v=19$m=8192,t=1,p=1$aa$bb",
		"$argon2id$v=18$m=8192,t=1,p=1$aa$bb",
		"$argon2id$v=19$m=0,t=1,p=1$aa$bb",
		"$argon2id$v=19$m=8192,t=1$aa$bb",
		"$argon2id$v=19$m=8192,t=1,p=1$!!!$bb",
	}
	for _, encoded := range badFormats {
		ok, err := logic.VerifyPassword("correct-horse-battery", encoded)
		if ok || !errors.Is(err, domainerrors.ErrInvalidInput) {
			t.Fatalf("VerifyPassword(%q) = (%v, %v), want (false, ErrInvalidInput)", encoded, ok, err)
		}
	}

	if _, err := logic.HashPassword("correct-horse-battery", []byte("short"), fastArgon2Params()); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("HashPassword(short salt) err = %v, want ErrInvalidInput", err)
	}
}

func TestCanRegister(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	usedAt := now.Add(-time.Hour)
	usedBy := "user-2"

	validInvite := &models.Invite{
		ID:        "inv-1",
		ExpiresAt: now.Add(time.Hour),
	}
	expiredInvite := &models.Invite{
		ID:        "inv-2",
		ExpiresAt: now,
	}
	usedInvite := &models.Invite{
		ID:            "inv-3",
		ExpiresAt:     now.Add(time.Hour),
		MaybeUsedByID: &usedBy,
		MaybeUsedAt:   &usedAt,
	}

	cases := []struct {
		name      string
		mode      models.RegistrationMode
		userCount int
		invite    *models.Invite
		wantRole  models.UserRole
		wantErr   error
	}{
		{
			name:      "bootstrap first user becomes admin without invite",
			mode:      models.RegistrationModeInvite,
			userCount: 0,
			wantRole:  models.UserRoleAdmin,
		},
		{
			name:      "closed mode blocks even bootstrap",
			mode:      models.RegistrationModeClosed,
			userCount: 0,
			wantErr:   domainerrors.ErrForbidden,
		},
		{
			name:      "second user without invite rejected",
			mode:      models.RegistrationModeInvite,
			userCount: 1,
			wantErr:   domainerrors.ErrForbidden,
		},
		{
			name:      "second user with valid invite becomes member",
			mode:      models.RegistrationModeInvite,
			userCount: 1,
			invite:    validInvite,
			wantRole:  models.UserRoleMember,
		},
		{
			name:      "second user with expired invite rejected",
			mode:      models.RegistrationModeInvite,
			userCount: 1,
			invite:    expiredInvite,
			wantErr:   domainerrors.ErrForbidden,
		},
		{
			name:      "second user with used invite rejected",
			mode:      models.RegistrationModeInvite,
			userCount: 1,
			invite:    usedInvite,
			wantErr:   domainerrors.ErrForbidden,
		},
		{
			name:      "closed mode rejects even valid invite",
			mode:      models.RegistrationModeClosed,
			userCount: 1,
			invite:    validInvite,
			wantErr:   domainerrors.ErrForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			role, err := logic.CanRegister(tc.mode, tc.userCount, tc.invite, now)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("CanRegister err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("CanRegister unexpected err: %v", err)
			}
			if role != tc.wantRole {
				t.Fatalf("CanRegister role = %q, want %q", role, tc.wantRole)
			}
		})
	}
}

func TestCanCreateInvite(t *testing.T) {
	t.Parallel()

	if err := logic.CanCreateInvite(models.User{Role: models.UserRoleAdmin}); err != nil {
		t.Fatalf("admin should create invite, got err: %v", err)
	}
	if err := logic.CanCreateInvite(models.User{Role: models.UserRoleMember}); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("member err = %v, want ErrForbidden", err)
	}
}

func TestIsSessionActive(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	if !logic.IsSessionActive(models.Session{ExpiresAt: now.Add(time.Second)}, now) {
		t.Fatal("expected future session to be active")
	}
	if logic.IsSessionActive(models.Session{ExpiresAt: now}, now) {
		t.Fatal("expected session expiring exactly at now to be inactive")
	}
	if logic.IsSessionActive(models.Session{ExpiresAt: now.Add(-time.Second)}, now) {
		t.Fatal("expected past session to be inactive")
	}
}

func TestIsOriginAllowed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		origin    string
		publicURL string
		want      bool
	}{
		{name: "exact https match", origin: "https://feitin.example.com", publicURL: "https://feitin.example.com", want: true},
		{name: "default https port normalized", origin: "https://feitin.example.com:443", publicURL: "https://feitin.example.com", want: true},
		{name: "public url with trailing path matches origin", origin: "https://feitin.example.com", publicURL: "https://feitin.example.com/app", want: true},
		{name: "case insensitive host", origin: "HTTPS://FEITIN.EXAMPLE.COM", publicURL: "https://feitin.example.com", want: true},
		{name: "explicit localhost port match", origin: "http://localhost:8080", publicURL: "http://localhost:8080", want: true},
		{name: "different port rejected", origin: "http://localhost:3000", publicURL: "http://localhost:8080", want: false},
		{name: "scheme downgrade rejected", origin: "http://feitin.example.com", publicURL: "https://feitin.example.com", want: false},
		{name: "subdomain rejected", origin: "https://evil.feitin.example.com", publicURL: "https://feitin.example.com", want: false},
		{name: "origin with path rejected", origin: "https://feitin.example.com/foo", publicURL: "https://feitin.example.com", want: false},
		{name: "null origin rejected", origin: "null", publicURL: "https://feitin.example.com", want: false},
		{name: "empty origin rejected", origin: "", publicURL: "https://feitin.example.com", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := logic.IsOriginAllowed(tc.origin, tc.publicURL)
			if got != tc.want {
				t.Fatalf("IsOriginAllowed(%q, %q) = %v, want %v", tc.origin, tc.publicURL, got, tc.want)
			}
		})
	}
}

func TestValidateRegistrationMode(t *testing.T) {
	t.Parallel()

	mode, err := logic.ValidateRegistrationMode(" INVITE ")
	if err != nil || mode != models.RegistrationModeInvite {
		t.Fatalf("ValidateRegistrationMode(invite) = (%q, %v)", mode, err)
	}
	mode, err = logic.ValidateRegistrationMode("closed")
	if err != nil || mode != models.RegistrationModeClosed {
		t.Fatalf("ValidateRegistrationMode(closed) = (%q, %v)", mode, err)
	}
	if _, err := logic.ValidateRegistrationMode("open"); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("ValidateRegistrationMode(open) err = %v, want ErrInvalidInput", err)
	}
}
