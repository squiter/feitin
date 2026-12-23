package test_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squiter/feitin/backend/internal/controllers"
	pushout "github.com/squiter/feitin/backend/internal/diplomat/push_out"
)

func generateClientPushKeys(t *testing.T) (p256dh string, auth string) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate client P256 key: %v", err)
	}
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatalf("generate client auth bytes: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(authBytes)
}

func TestRemindersWebPushDeliveryIdempotencyPruningAndIsolation(t *testing.T) {
	t.Parallel()

	vapidPub, vapidPriv, err := pushout.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys failed: %v", err)
	}

	// Fake Web Push service speaking real HTTP (returns 201 for /ok and 410 Gone for /gone).
	var (
		mu              sync.Mutex
		receivedHeaders []string
		receivedBodies  int
	)
	fakePush := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		receivedHeaders = append(receivedHeaders, r.Header.Get("Authorization"))
		if len(body) > 0 {
			receivedBodies++
		}
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/gone") {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(fakePush.Close)

	sender := pushout.NewWebPushClient("mailto:test@example.com", vapidPub, vapidPriv, fakePush.Client())
	app := newTestApp(t, appOptions{
		publicURL:         "http://localhost:8080",
		pushSender:        sender,
		vapidPublicKey:    vapidPub,
		allowLoopbackHTTP: true,
	})
	userA, userB := setupTwoUsers(t, app)

	// 1. VAPID public key endpoint reports enabled=true.
	vapidRes := app.doJSON(t, userA, http.MethodGet, "/api/v1/push/vapid-public-key", nil, "")
	if vapidRes.StatusCode != http.StatusOK {
		t.Fatalf("GET vapid-public-key status = %d, want 200", vapidRes.StatusCode)
	}
	vapidBody := decodeBody[struct {
		Enabled   bool   `json:"enabled"`
		PublicKey string `json:"public_key"`
	}](t, vapidRes)
	if !vapidBody.Enabled || vapidBody.PublicKey != vapidPub {
		t.Fatalf("unexpected vapid response: %+v", vapidBody)
	}

	// 2. Register two push subscriptions for User A: one valid (/ok) and one expired (/gone).
	p256dhOK, authOK := generateClientPushKeys(t)
	sub1 := app.doJSON(t, userA, http.MethodPost, "/api/v1/push/subscriptions", map[string]any{
		"endpoint": fakePush.URL + "/ok",
		"keys":     map[string]string{"p256dh": p256dhOK, "auth": authOK},
	}, app.publicURL)
	if sub1.StatusCode != http.StatusCreated {
		t.Fatalf("subscribe /ok status = %d, want 201", sub1.StatusCode)
	}
	_ = sub1.Body.Close()

	p256dhGone, authGone := generateClientPushKeys(t)
	sub2 := app.doJSON(t, userA, http.MethodPost, "/api/v1/push/subscriptions", map[string]any{
		"endpoint": fakePush.URL + "/gone",
		"keys":     map[string]string{"p256dh": p256dhGone, "auth": authGone},
	}, app.publicURL)
	if sub2.StatusCode != http.StatusCreated {
		t.Fatalf("subscribe /gone status = %d, want 201", sub2.StatusCode)
	}
	_ = sub2.Body.Close()

	// 3. User A creates two personal tasks: one stays open, one will be completed before remind_at.
	openTask := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title": "Take medicine",
	}, app.publicURL)).Task

	doneTask := decodeBody[struct{ Task taskJSON }](t, app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"title": "Already finished task",
	}, app.publicURL)).Task

	// User B cannot create a reminder on User A's personal task (404).
	remTime := app.clock.Now().Add(10 * time.Minute).Format(time.RFC3339)
	unauthRem := app.doJSON(t, userB, http.MethodPost, "/api/v1/tasks/"+openTask.ID+"/reminders", map[string]any{
		"remind_at": remTime,
	}, app.publicURL)
	if unauthRem.StatusCode != http.StatusNotFound {
		t.Fatalf("user B reminder on user A personal task = %d, want 404", unauthRem.StatusCode)
	}
	_ = unauthRem.Body.Close()

	// User A schedules reminders on both tasks, then completes doneTask before remind_at.
	remOpenRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+openTask.ID+"/reminders", map[string]any{
		"remind_at": remTime,
	}, app.publicURL)
	if remOpenRes.StatusCode != http.StatusCreated {
		t.Fatalf("create open task reminder status = %d, want 201", remOpenRes.StatusCode)
	}
	remOpen := decodeBody[struct {
		Reminder struct {
			ID string `json:"id"`
		} `json:"reminder"`
	}](t, remOpenRes).Reminder

	remDoneRes := app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+doneTask.ID+"/reminders", map[string]any{
		"remind_at": remTime,
	}, app.publicURL)
	if remDoneRes.StatusCode != http.StatusCreated {
		t.Fatalf("create done task reminder status = %d, want 201", remDoneRes.StatusCode)
	}
	_ = remDoneRes.Body.Close()

	// User B cannot delete User A's reminder (404).
	delUnauth := app.doJSON(t, userB, http.MethodDelete, "/api/v1/reminders/"+remOpen.ID, nil, app.publicURL)
	if delUnauth.StatusCode != http.StatusNotFound {
		t.Fatalf("user B delete user A reminder = %d, want 404", delUnauth.StatusCode)
	}
	_ = delUnauth.Body.Close()

	// Complete doneTask so its reminder must NOT fire.
	_ = app.doJSON(t, userA, http.MethodPost, "/api/v1/tasks/"+doneTask.ID+"/complete", nil, app.publicURL).Body.Close()

	// 4. Advance clock past remind_at and dispatch due reminders.
	app.clock.Advance(15 * time.Minute)
	summary1, err := controllers.DispatchDueReminders(context.Background(), app.reminderDeps)
	if err != nil {
		t.Fatalf("DispatchDueReminders failed: %v", err)
	}
	if summary1.Checked != 1 || summary1.Sent != 1 || summary1.PrunedEndpoints != 1 {
		t.Fatalf("unexpected first dispatch summary: %+v (want Checked=1, Sent=1, Pruned=1)", summary1)
	}

	// Verify fake Push service received encrypted payload + real VAPID Authorization header.
	mu.Lock()
	gotHeaders := append([]string(nil), receivedHeaders...)
	gotBodies := receivedBodies
	mu.Unlock()
	if len(gotHeaders) != 2 || gotBodies != 2 {
		t.Fatalf("expected 2 push HTTP calls (ok + gone), got headers=%d bodies=%d", len(gotHeaders), gotBodies)
	}
	for _, h := range gotHeaders {
		if !strings.HasPrefix(h, "vapid ") {
			t.Fatalf("expected VAPID Authorization header, got %q", h)
		}
	}

	// 5. Second dispatch tick must be a complete no-op (idempotent sent_at).
	summary2, err := controllers.DispatchDueReminders(context.Background(), app.reminderDeps)
	if err != nil {
		t.Fatalf("second DispatchDueReminders failed: %v", err)
	}
	if summary2.Checked != 0 || summary2.Sent != 0 {
		t.Fatalf("expected second tick to send nothing, got %+v", summary2)
	}

	// 6. Fresh read confirms the 410 Gone subscription was pruned from SQLite, leaving only /ok.
	listSubs := decodeBody[struct {
		Subscriptions []struct {
			Endpoint string `json:"endpoint"`
		} `json:"subscriptions"`
	}](t, app.doJSON(t, userA, http.MethodGet, "/api/v1/push/subscriptions", nil, ""))
	if len(listSubs.Subscriptions) != 1 || !strings.HasSuffix(listSubs.Subscriptions[0].Endpoint, "/ok") {
		t.Fatalf("expected only /ok subscription remaining after 410 pruning, got %+v", listSubs.Subscriptions)
	}
}
