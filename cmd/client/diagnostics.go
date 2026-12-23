package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"screengate/internal/clientdiag"
)

type clientDiagnostics struct {
	dir      string
	progress atomic.Uint64
	mu       sync.Mutex
}

func (d *clientDiagnostics) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path := d.logPath("client", clientdiag.Day(time.Now()))
	n, err := appendLog(path, p)
	if err == nil {
		err = trimLog(path)
	}
	return n, err
}

func (d *clientDiagnostics) logPath(kind, day string) string {
	return filepath.Join(d.dir, kind+"-"+day+".log")
}

func appendLog(path string, p []byte) (int, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return file.Write(p)
}

func trimLog(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= clientdiag.MaxLogBytes {
		return err
	}
	tail, err := readLogTail(path, clientdiag.MaxLogBytes/2)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".log-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(tail)
	closeErr := temp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}

func readLogTail(path string, limit int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > int64(limit) {
		if _, err := file.Seek(info.Size()-int64(limit), io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(file, int64(limit)))
}

func (d *clientDiagnostics) openCrashLog(day string) error {
	file, err := os.OpenFile(d.logPath("crash", day), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	return debug.SetCrashOutput(file, debug.CrashOptions{})
}

const stallSample = 5 * time.Second

type stallDetector struct {
	lastSample   time.Time
	lastProgress uint64
	missed       int
}

func (s *stallDetector) stalled(at time.Time, progress uint64) bool {
	gap := at.Sub(s.lastSample)
	if s.lastSample.IsZero() || gap > 2*stallSample || progress != s.lastProgress {
		s.missed = 0
	} else {
		s.missed++
	}
	s.lastSample, s.lastProgress = at, progress
	return s.missed == 12
}

func (d *clientDiagnostics) watch(ctx context.Context, crashDay string) {
	ticker := time.NewTicker(stallSample)
	defer ticker.Stop()
	var stall stallDetector
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			day := clientdiag.Day(now)
			if day != crashDay && d.openCrashLog(day) == nil {
				crashDay = day
			}
			if stall.stalled(now, d.progress.Load()) {
				stack := make([]byte, clientdiag.MaxLogBytes/2)
				n := runtime.Stack(stack, true)
				header := fmt.Appendf(nil, "\n%s | client %s | client loop stalled for at least one minute\n", now.UTC().Format(time.RFC3339), clientVersion)
				_, _ = appendLog(d.logPath("crash", day), append(header, stack[:n]...))
			}
		}
	}
}

func (d *clientDiagnostics) upload(ctx context.Context, config clientConfig, client *http.Client) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	sent := make(map[string][]byte)
	endpoint := strings.TrimSuffix(config.Server, "/heartbeat") + "/client-logs"
	for {
		now := time.Now()
		cutoff := clientdiag.OldestDay(now)
		for _, kind := range []string{"crash", "client"} {
			old, _ := filepath.Glob(filepath.Join(d.dir, kind+"-????-??-??.log"))
			for _, path := range old {
				day := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), kind+"-"), ".log")
				if _, err := time.Parse(time.DateOnly, day); err == nil && day < cutoff {
					_ = os.Remove(path)
					delete(sent, path)
				}
			}
			for offset := 0; offset >= -6; offset-- {
				day := clientdiag.Day(now.UTC().AddDate(0, 0, offset))
				path := d.logPath(kind, day)
				d.mu.Lock()
				body, err := readLogTail(path, clientdiag.MaxLogBytes)
				d.mu.Unlock()
				if err != nil || len(body) == 0 {
					continue
				}
				body = bytes.ReplaceAll(body, []byte(config.Token), []byte("[redacted]"))
				if bytes.Equal(body, sent[path]) {
					continue
				}
				if sendClientLog(ctx, client, endpoint, config.Token, day, kind, body) == nil {
					sent[path] = body
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func sendClientLog(ctx context.Context, client *http.Client, endpoint, token, day, kind string, body []byte) error {
	query := url.Values{"day": {day}, "kind": {kind}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "text/plain; charset=utf-8")
	request.Header.Set("User-Agent", "ScreenGate-Client/"+clientVersion)
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return httpStatusError{status: response.StatusCode}
	}
	return nil
}

func startClientDiagnostics(ctx context.Context, dir string, config clientConfig, client *http.Client) *clientDiagnostics {
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Printf("cannot start client diagnostics: %v", err)
		return nil
	}
	d := &clientDiagnostics{dir: dir}
	log.SetOutput(d)
	log.SetFlags(log.LstdFlags | log.LUTC)
	log.Printf("client_version=%s started", clientVersion)
	debug.SetTraceback("all")
	crashDay := clientdiag.Day(time.Now())
	if err := d.openCrashLog(crashDay); err != nil {
		log.Printf("cannot open client crash log: %v", err)
		crashDay = ""
	}
	go d.watch(ctx, crashDay)
	go d.upload(ctx, config, client)
	return d
}
