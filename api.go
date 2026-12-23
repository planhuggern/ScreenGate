package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"screengate/internal/screenpolicy"
)

type response struct {
	Policy            *screenpolicy.Rules `json:"policy,omitempty"`
	UsageAck          string              `json:"usage_ack,omitempty"`
	Timezone          string              `json:"timezone,omitempty"`
	Action            string              `json:"action"`
	Message           string              `json:"message"`
	DailyTotalSeconds int                 `json:"daily_total_seconds"`
	PolicyVersion     int                 `json:"policy_version"`
	RemainingSeconds  int                 `json:"remaining_seconds"`
	QuotaSeconds      int                 `json:"quota_seconds"`
	Unlimited         bool                `json:"unlimited"`
	LeaseSeconds      int                 `json:"lease_seconds"`
	Reason            string              `json:"reason"`
	ServerTime        time.Time           `json:"server_time"`
	PolicyDate        string              `json:"policy_date"`
	NextAllowedAt     time.Time           `json:"next_allowed_at,omitempty"`
	NextTransitionAt  time.Time           `json:"next_transition_at,omitempty"`
	NextLockAt        time.Time           `json:"next_lock_at,omitempty"`
}

type focusEvent struct {
	Type          string    `json:"type"`
	DeviceID      string    `json:"device_id"`
	User          string    `json:"user"`
	PreviousApp   string    `json:"previous_app"`
	ActiveSeconds int       `json:"active_seconds"`
	Timestamp     time.Time `json:"timestamp"`
}

func eventHandler(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var event focusEvent
	if err := decodeJSON(w, r, &event); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if event.Type != "focus_changed" || !validIdentity(event.DeviceID) || !validIdentity(event.User) || !validIdentity(event.PreviousApp) || event.ActiveSeconds < 0 || event.ActiveSeconds > 86400 || event.Timestamp.IsZero() {
		writeAPIError(w, http.StatusBadRequest, "invalid event")
		return
	}
	if !bindDeviceIdentity(r, &event.User, &event.DeviceID) {
		writeAPIError(w, http.StatusForbidden, "device identity mismatch")
		return
	}
	// Quotas need time, not a history of applications or browsing.
	w.WriteHeader(http.StatusOK)
}

func (a *application) heartbeatHandler(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var h heartbeat
	receivedAt := a.service.now()
	status, monitorReason := http.StatusBadRequest, "invalid_json"
	var result heartbeatResult
	defer func() {
		a.observeHeartbeat(r, h, result, receivedAt, status, monitorReason)
	}()
	payload := struct {
		*heartbeat
		ActiveSeconds        *int `json:"active_seconds"`
		SupportsWeekdayStart bool `json:"supports_weekday_start"`
	}{heartbeat: &h}
	if err := decodeJSON(w, r, &payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if payload.ActiveSeconds != nil {
		h.ActiveSeconds = *payload.ActiveSeconds
		h.ReportedActivityPresent = true
	}
	monitorReason = "invalid_heartbeat"
	if !validIdentity(h.DeviceID) || !validIdentity(h.User) {
		writeAPIError(w, http.StatusBadRequest, "invalid heartbeat")
		return
	}
	if !bindDeviceIdentity(r, &h.User, &h.DeviceID) {
		status, monitorReason = http.StatusForbidden, "identity_mismatch"
		writeAPIError(w, http.StatusForbidden, "device identity mismatch")
		return
	}
	var err error
	result, err = a.service.recordHeartbeat(h)
	if err != nil {
		if errors.Is(err, errInvalidHeartbeat) {
			writeAPIError(w, http.StatusBadRequest, "invalid heartbeat")
			return
		}
		log.Printf("heartbeat: %v", err)
		status, monitorReason = http.StatusServiceUnavailable, "decision_unavailable"
		writeAPIError(w, http.StatusServiceUnavailable, "screen-time decision unavailable")
		return
	}
	status, monitorReason = http.StatusOK, result.Reason
	a.recordDeviceSeen(r, result.ReportedAt)
	if result.Policy != nil && h.ClientVersion < "2026.12.21.1" {
		// Older clients only support whole hours on weekdays. Round up for
		// offline enforcement, but allow them to validate live replies from 08:30.
		start := result.Policy.DailyStartMinute
		at := result.ServerTime
		minute := at.Hour()*60 + at.Minute()
		hour := (start + 59) / 60
		if minute >= start && minute < hour*60 && at.Weekday() != time.Saturday && at.Weekday() != time.Sunday {
			hour = start / 60
		}
		result.Policy.WeekdayStartHour = hour
		result.Policy.WeekendStartMinute = start
		result.Policy.DailyStartMinute = 0
	}
	if (result.Reason == screenpolicy.WeekdayStartReason && !payload.SupportsWeekdayStart) ||
		(result.Reason == screenpolicy.WeekendStartReason && h.ClientVersion < "2026.12.04.1") {
		// Older clients accept a standalone lock but cannot validate this rule in a snapshot.
		result.Policy = nil
		result.Reason = "schedule"
	}
	if result.Policy != nil && result.Policy.BonusSeconds < 0 && h.ClientVersion < "2026.12.22.1" {
		// Legacy snapshots can express the reduced quota as today's weekday quota.
		// A one-second quota with zero remaining represents an exhausted zero quota.
		result.Policy.BonusSeconds = 0
		if !result.Unlimited {
			day := result.Policy.Day(result.ServerTime.Weekday())
			day.Configured = true
			result.QuotaSeconds = max(1, result.QuotaSeconds)
			day.QuotaSeconds = result.QuotaSeconds
			result.Policy.Weekdays[day.Weekday] = day
		}
	}
	writeJSON(w, http.StatusOK, response{
		Policy: result.Policy, UsageAck: result.UsageAck, Timezone: result.Timezone,
		Action: result.Action, Message: "ok", Reason: result.Reason,
		DailyTotalSeconds: result.DailyTotalSeconds, PolicyVersion: result.PolicyVersion,
		RemainingSeconds: result.RemainingSeconds, QuotaSeconds: result.QuotaSeconds,
		Unlimited: result.Unlimited, LeaseSeconds: result.LeaseSeconds,
		ServerTime: result.ServerTime, PolicyDate: result.PolicyDate,
		NextAllowedAt: result.NextAllowedAt, NextTransitionAt: result.NextTransitionAt,
		NextLockAt: result.NextLockAt,
	})
}

func (a *application) healthHandler(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.service.repository.db.PingContext(ctx); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
