package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"screengate/internal/clientdiag"
)

func TestRuntimeCrashWrittenToDiagnosticFile(t *testing.T) {
	const day = "2026-12-23"
	if dir := os.Getenv("SCREENGATE_TEST_CRASH_DIR"); dir != "" {
		d := clientDiagnostics{dir: dir}
		if err := d.openCrashLog(day); err != nil {
			os.Exit(3)
		}
		panic("test crash for ScreenGate")
	}
	d := clientDiagnostics{dir: t.TempDir()}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRuntimeCrashWrittenToDiagnosticFile$")
	cmd.Env = append(os.Environ(), "SCREENGATE_TEST_CRASH_DIR="+d.dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("client subprocess did not crash")
	}
	data, err := os.ReadFile(d.logPath("crash", day))
	if err != nil || !strings.Contains(string(data), "panic: test crash for ScreenGate") {
		t.Fatalf("crash log missing runtime traceback: %v", err)
	}
}

func TestStallDetectorIgnoresSuspendAndRecordsOneReportPerStall(t *testing.T) {
	at := time.Now()
	var detector stallDetector
	if detector.stalled(at, 0) || detector.stalled(at.Add(time.Hour), 0) {
		t.Fatal("suspend triggered a stall")
	}
	at = at.Add(time.Hour)
	for i := 1; i <= 14; i++ {
		if got := detector.stalled(at.Add(time.Duration(i)*stallSample), 0); got != (i == 12) {
			t.Fatalf("sample %d: stalled=%v", i, got)
		}
	}
	if detector.stalled(at.Add(15*stallSample), 1) {
		t.Fatal("progress did not clear the stall")
	}
}

func TestDiagnosticsUploadExistingCrashWithoutTokenInLog(t *testing.T) {
	const token = "test-device-token"
	d := clientDiagnostics{dir: t.TempDir()}
	day := clientdiag.Day(time.Now())
	if err := os.WriteFile(d.logPath("crash", day), []byte("panic "+token), 0600); err != nil {
		t.Fatal(err)
	}
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/client-logs" || r.URL.Query().Get("day") != day ||
			r.URL.Query().Get("kind") != "crash" || r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.upload(ctx, clientConfig{Server: server.URL + "/heartbeat", Token: token}, server.Client())
	}()
	defer func() {
		cancel()
		<-done
	}()
	select {
	case body := <-received:
		if body != "panic [redacted]" {
			t.Fatal("upload did not redact the device token")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("existing crash log was not uploaded on startup")
	}
}
