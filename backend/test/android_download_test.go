package test_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateAndroidDownload(t *testing.T) {
	t.Parallel()
	app := newTestApp(t, appOptions{publicURL: "http://feitin.example.com"})
	const endpoint = "/api/v1/android/download"
	admin, member := newBrowserClient(t), newBrowserClient(t)
	register := func(client *http.Client, email, token string) {
		t.Helper()
		res := app.doJSON(t, client, http.MethodPost, "/api/v1/auth/register", map[string]string{
			"display_name": "Tester", "email": email, "password": "sample-password-for-tests", "invite_token": token,
		}, app.publicURL)
		defer res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("register: %s", res.Status)
		}
	}
	register(admin, "admin@example.com", "")
	invite := app.doJSON(t, admin, http.MethodPost, "/api/v1/auth/invites", nil, app.publicURL)
	register(member, "tester@example.com", decodeBody[inviteResp](t, invite).Token)

	download := func(client *http.Client, status int, expected string) {
		t.Helper()
		res := app.doJSON(t, client, http.MethodGet, endpoint, nil, "")
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("download: got %s, want %d", res.Status, status)
		}
		if status != http.StatusOK {
			return
		}
		data, err := io.ReadAll(res.Body)
		if err != nil || string(data) != expected {
			t.Fatalf("downloaded %q: %v", data, err)
		}
		if res.Header.Get("Cache-Control") != "private, no-store" ||
			res.Header.Get("Content-Type") != "application/vnd.android.package-archive" ||
			res.Header.Get("Content-Disposition") != `attachment; filename="Feitin.apk"` {
			t.Fatalf("unexpected APK headers: %v", res.Header)
		}
	}
	download(member, http.StatusNotFound, "")
	dir := filepath.Join(filepath.Dir(app.dbPath), "android")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	publish := func(version string) {
		t.Helper()
		tmp := filepath.Join(dir, ".incoming")
		if err := os.WriteFile(tmp, []byte(version), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(dir, "Feitin.apk")); err != nil {
			t.Fatal(err)
		}
	}
	publish("previous")
	download(newBrowserClient(t), http.StatusUnauthorized, "")
	download(member, http.StatusOK, "previous")
	publish("updated")
	download(member, http.StatusOK, "updated")
	logout := app.doJSON(t, member, http.MethodPost, "/api/v1/auth/logout", nil, app.publicURL)
	_ = logout.Body.Close()
	download(member, http.StatusUnauthorized, "")
}
