package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"screengate/internal/clientdiag"
)

func TestClientLogHistoryIsPrivateAndDateLimited(t *testing.T) {
	a := securedApplication(t)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	a.service.now = func() time.Time { return now }
	device := enrolledDevice(t, a, "child", "pc")
	identity, err := a.service.repository.deviceByToken(device.Token)
	if err != nil {
		t.Fatal(err)
	}
	upload := func(day, kind, token, content string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/client-logs?day="+day+"&kind="+kind, strings.NewReader(content))
		req.Header.Set("Authorization", "Bearer "+token)
		if w := serve(a, req); w.Code != status {
			t.Fatalf("upload %s/%s: status=%d, want %d", day, kind, w.Code, status)
		}
	}
	upload("2026-12-17", "client", device.Token, "oldest", http.StatusNoContent)
	upload("2026-12-16", "client", device.Token, "expired", http.StatusBadRequest)
	upload("2026-12-24", "client", device.Token, "future", http.StatusBadRequest)
	upload("2026-12-23", "crash", "", "unauthenticated", http.StatusUnauthorized)
	upload("2026-12-23", "crash", device.Token, strings.Repeat("x", clientdiag.MaxLogBytes+1), http.StatusBadRequest)
	upload("2026-12-23", "crash", device.Token, "snapshot before retry", http.StatusNoContent)
	upload("2026-12-23", "crash", device.Token, "panic "+device.Token, http.StatusNoContent)

	path := a.adminPath + "/devices/logs?device=" + identity.ID
	if w := serve(a, httptest.NewRequest(http.MethodGet, path, nil)); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated download status=%d", w.Code)
	}
	download := func() string {
		t.Helper()
		w := serve(a, adminRequest(a, http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("download status=%d headers=%v", w.Code, w.Header())
		}
		return w.Body.String()
	}
	body := download()
	if !strings.Contains(body, "oldest") || !strings.Contains(body, "panic [redacted]") ||
		strings.Contains(body, device.Token) || strings.Contains(body, "snapshot before retry") {
		t.Fatal("download did not contain the current, sanitized snapshots")
	}
	now = now.AddDate(0, 0, 1)
	if strings.Contains(download(), "oldest") {
		t.Fatal("expired log remained visible")
	}
}
