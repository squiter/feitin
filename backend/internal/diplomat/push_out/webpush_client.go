package pushout

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/squiter/feitin/backend/internal/logic"
	"github.com/squiter/feitin/backend/internal/models"
)

// WebPushClient delivers encrypted Web Push (VAPID) notifications to browser push services.
type WebPushClient struct {
	subject    string
	publicKey  string
	privateKey string
	httpClient *http.Client
}

// NewWebPushClient creates a VAPID Web Push sender. If httpClient is nil, a default timeout client is used.
func NewWebPushClient(subject, publicKey, privateKey string, httpClient *http.Client) *WebPushClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	// webpush-go expects subscriber without "mailto:" prefix (it prepends "mailto:" automatically unless http/https).
	cleanSubject := strings.TrimPrefix(strings.TrimSpace(subject), "mailto:")
	return &WebPushClient{
		subject:    cleanSubject,
		publicKey:  strings.TrimSpace(publicKey),
		privateKey: strings.TrimSpace(privateKey),
		httpClient: httpClient,
	}
}

// GenerateVAPIDKeys generates a new ECDSA P-256 keypair encoded for FEITIN_VAPID_* environment variables.
func GenerateVAPIDKeys() (publicKey string, privateKey string, err error) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return "", "", fmt.Errorf("generate vapid keys: %w", err)
	}
	return pub, priv, nil
}

type pushWirePayload struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	TaskID string `json:"task_id,omitempty"`
	URL    string `json:"url"`
}

// Send encrypts payload and delivers it to sub's browser push endpoint using VAPID.
func (c *WebPushClient) Send(
	ctx context.Context,
	sub models.PushSubscription,
	payload models.PushPayload,
) (models.PushDeliveryResult, error) {
	encoded, err := json.Marshal(pushWirePayload{
		Title:  payload.Title,
		Body:   payload.Body,
		TaskID: payload.TaskID,
		URL:    payload.URL,
	})
	if err != nil {
		return models.PushDeliveryResult{}, fmt.Errorf("marshal push payload: %w", err)
	}

	resp, err := webpush.SendNotificationWithContext(ctx, encoded, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.P256DH,
			Auth:   sub.Auth,
		},
	}, &webpush.Options{
		Subscriber:      c.subject,
		VAPIDPublicKey:  c.publicKey,
		VAPIDPrivateKey: c.privateKey,
		TTL:             3600,
		Urgency:         webpush.UrgencyHigh,
		HTTPClient:      c.httpClient,
	})
	if err != nil {
		return models.PushDeliveryResult{}, fmt.Errorf("send webpush notification: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	expired := logic.IsSubscriptionExpiredStatus(resp.StatusCode)
	result := models.PushDeliveryResult{
		StatusCode: resp.StatusCode,
		Expired:    expired,
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return result, nil
	}
	if expired {
		return result, nil
	}
	bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	msg := strings.TrimSpace(string(bodySnippet))
	if msg != "" {
		return result, fmt.Errorf("push service returned status %d: %s", resp.StatusCode, msg)
	}
	return result, fmt.Errorf("push service returned status %d", resp.StatusCode)
}
