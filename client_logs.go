package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"screengate/internal/clientdiag"
)

func (a *application) storeClientLog(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	d := r.Context().Value(deviceContextKey{}).(deviceIdentity)
	day, kind := r.URL.Query().Get("day"), r.URL.Query().Get("kind")
	now := a.service.now()
	if _, err := time.Parse(time.DateOnly, day); err != nil || day < clientdiag.OldestDay(now) || day > clientdiag.Day(now) ||
		(kind != "client" && kind != "crash") {
		writeAPIError(w, http.StatusBadRequest, "invalid log date or type")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, clientdiag.MaxLogBytes))
	if err != nil || len(body) == 0 {
		writeAPIError(w, http.StatusBadRequest, "empty or oversized client log")
		return
	}
	body = bytes.ReplaceAll(body, []byte(r.Header.Get("Authorization")[7:]), []byte("[redacted]"))
	_, err = a.service.repository.db.ExecContext(r.Context(), `INSERT INTO client_logs (device, day, kind, content)
		SELECT id, ?, ?, ? FROM devices WHERE id = ? AND revoked = 0
		ON CONFLICT(device, day, kind) DO UPDATE SET content = excluded.content`, day, kind, body, d.ID)
	if err != nil {
		log.Printf("store client log: %v", err)
		writeAPIError(w, http.StatusServiceUnavailable, "could not store client log")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *application) downloadClientLogs(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	rows, err := a.service.repository.db.QueryContext(r.Context(), `SELECT day, kind, content FROM client_logs
		WHERE device = ? AND day >= ? ORDER BY day, kind`, r.URL.Query().Get("device"), clientdiag.OldestDay(a.service.now()))
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var report bytes.Buffer
	for rows.Next() {
		var day, kind string
		var content []byte
		if err := rows.Scan(&day, &kind, &content); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(&report, "=== %s UTC | %s ===\n", day, kind)
		report.Write(content)
		report.WriteString("\n\n")
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if report.Len() == 0 {
		http.Error(w, "Ingen klientlogger de siste sju dagene.", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="screengate-klientlogg.txt"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = report.WriteTo(w)
}

func (a *application) maintainClientLogs(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := a.service.repository.db.ExecContext(ctx, "DELETE FROM client_logs WHERE day < ?", clientdiag.OldestDay(a.service.now())); err != nil && ctx.Err() == nil {
			log.Printf("prune client logs: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
