package logic_test

import (
	"errors"
	"testing"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

func TestValidatePushSubscription(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name              string
		input             models.CreatePushSubscriptionInput
		allowLoopbackHTTP bool
		wantErr           error
	}{
		{
			name: "valid https apple push endpoint",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "https://web.push.apple.com/QAbc123",
				P256DH:   "BExampleKey",
				Auth:     "ExampleAuth",
			},
		},
		{
			name: "http rejected in production",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "http://127.0.0.1:9999/push",
				P256DH:   "BExampleKey",
				Auth:     "ExampleAuth",
			},
			allowLoopbackHTTP: false,
			wantErr:           domainerrors.ErrInvalidInput,
		},
		{
			name: "loopback http allowed when test flag set",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "http://127.0.0.1:9999/push",
				P256DH:   "BExampleKey",
				Auth:     "ExampleAuth",
			},
			allowLoopbackHTTP: true,
		},
		{
			name: "non-loopback http always rejected",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "http://evil.example.com/push",
				P256DH:   "BExampleKey",
				Auth:     "ExampleAuth",
			},
			allowLoopbackHTTP: true,
			wantErr:           domainerrors.ErrInvalidInput,
		},
		{
			name: "missing p256dh rejected",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "https://fcm.googleapis.com/fcm/send/abc",
				Auth:     "ExampleAuth",
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
		{
			name: "missing auth rejected",
			input: models.CreatePushSubscriptionInput{
				Endpoint: "https://fcm.googleapis.com/fcm/send/abc",
				P256DH:   "BExampleKey",
			},
			wantErr: domainerrors.ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := logic.ValidatePushSubscription(tc.input, tc.allowLoopbackHTTP)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ValidatePushSubscription err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateRemindAtAndExpiredStatus(t *testing.T) {
	t.Parallel()

	ts, err := logic.ValidateRemindAt("2026-12-23T17:30:00-03:00")
	if err != nil {
		t.Fatalf("ValidateRemindAt unexpected err: %v", err)
	}
	if ts.Format("2006-01-02T15:04:05Z") != "2026-12-23T20:30:00Z" {
		t.Fatalf("ValidateRemindAt normalized UTC = %s, want 2026-12-23T20:30:00Z", ts)
	}

	if _, err := logic.ValidateRemindAt("2026-12-23"); !errors.Is(err, domainerrors.ErrInvalidInput) {
		t.Fatalf("ValidateRemindAt(date-only) err = %v, want ErrInvalidInput", err)
	}

	if !logic.IsSubscriptionExpiredStatus(410) || !logic.IsSubscriptionExpiredStatus(404) {
		t.Fatal("404 and 410 must be treated as expired push subscriptions")
	}
	if logic.IsSubscriptionExpiredStatus(201) || logic.IsSubscriptionExpiredStatus(500) {
		t.Fatal("201 and 500 must not be treated as expired push subscriptions")
	}
}
