package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"screengate/internal/screenpolicy"
)

func TestHeartbeatEnforcesDailyStart(t *testing.T) {
	a := securedApplication(t)
	d := enrolledDevice(t, a, "child", "pc")
	location := osloLocation(t)
	now := time.Date(2026, 11, 9, 8, 29, 59, 0, location)
	a.service.now = func() time.Time { return now }
	a.service.location = location
	if err := a.service.setUserWarningOnly(d.User, true); err != nil {
		t.Fatal(err)
	}
	// Sunday's overnight rule must not grant access on Monday morning.
	if err := a.service.setWeekdayPolicies(d.User, []weekdayPolicy{
		{Weekday: int(time.Sunday), Configured: true, StartMinute: 22 * 60, EndMinute: 15 * 60},
	}); err != nil {
		t.Fatal(err)
	}
	heartbeat := func(version string, supportsWeekdayStart bool) response {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"user": d.User, "device_id": d.DeviceID, "supports_weekday_start": supportsWeekdayStart, "client_version": version,
		})
		if err != nil {
			t.Fatal(err)
		}
		w := serve(a, deviceRequest(d.Token, string(body)))
		var got response
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("heartbeat: %d %v %s", w.Code, err, w.Body.String())
		}
		return got
	}
	if got := heartbeat("2026.12.21.1", true); got.Action != "lock" || got.Reason != screenpolicy.WeekdayStartReason ||
		got.Policy == nil || !got.Policy.WarningOnly || got.Policy.Allows(now) || !got.NextAllowedAt.Equal(now.Add(time.Second)) {
		t.Fatalf("weekday lock: %+v", got)
	}
	if got := heartbeat("", false); got.Action != "lock" || got.Reason != "schedule" || got.Policy != nil {
		t.Fatalf("legacy lock: %+v", got)
	}
	now = now.Add(time.Second)
	if got := heartbeat("2026.12.21.1", true); got.Action != "allow" {
		t.Fatalf("weekday at 08:30: %+v", got)
	}
	if err := a.service.setWeekdayPolicies(d.User, nil); err != nil {
		t.Fatal(err)
	}
	for day := 9; day <= 15; day++ {
		opening := time.Date(2026, 11, day, 8, 30, 0, 0, location)
		reason := screenpolicy.WeekdayStartReason
		if opening.Weekday() == time.Saturday || opening.Weekday() == time.Sunday {
			reason = screenpolicy.WeekendStartReason
		}
		now = opening.Add(-time.Second)
		if got := heartbeat("2026.12.21.1", true); got.Action != "lock" || got.Reason != reason ||
			got.Policy == nil || !got.Policy.WarningOnly || got.Policy.Allows(now) ||
			!got.NextAllowedAt.Equal(opening) || !got.NextTransitionAt.Equal(opening) {
			t.Fatalf("morning lock on %s: %+v", now, got)
		}
		if got := heartbeat("2026.12.04.1", true); got.Action != "lock" || got.Reason != reason ||
			got.Policy == nil || got.Policy.Allows(now) {
			t.Fatalf("legacy morning lock on %s: %+v", now, got)
		}
		if reason == screenpolicy.WeekendStartReason {
			if got := heartbeat("2026.12.02.1", true); got.Action != "lock" || got.Reason != "schedule" || got.Policy != nil {
				t.Fatalf("legacy weekend lock on %s: %+v", now, got)
			}
		}
		now = opening
		for _, version := range []string{"2026.12.21.1", "2026.12.04.1"} {
			if got := heartbeat(version, true); got.Action != "allow" || got.Policy == nil || !got.Policy.Allows(now) {
				t.Fatalf("client %s at 08:30 on %s: %+v", version, now, got)
			}
		}
	}
}

func TestHeartbeatPublishesCalendarRulesAlongsideCurrentDecision(t *testing.T) {
	a := securedApplication(t)
	d := enrolledDevice(t, a, "child", "pc")
	location, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 28, 19, 0, 0, 0, location)
	a.service.now = func() time.Time { return now }
	a.service.location = location
	if err := a.service.setUserQuota(d.User, 1800); err != nil {
		t.Fatal(err)
	}
	if err := a.service.setWeekdayPolicies(d.User, []weekdayPolicy{
		{Weekday: int(time.Wednesday), Configured: true, QuotaSeconds: 600, StartMinute: 18 * 60, EndMinute: 20 * 60},
		{Weekday: int(time.Thursday), Configured: true, Disabled: true, EndMinute: 1440},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.service.adjustBonusMinutes(d.User, 5); err != nil {
		t.Fatal(err)
	}
	for _, paused := range []bool{false, true} {
		if err := a.service.setUserPaused(d.User, paused); err != nil {
			t.Fatal(err)
		}
		h := measuredHeartbeat(d.User, d.DeviceID, "report", "batch", now.Add(-time.Minute), now)
		body, _ := json.Marshal(h)
		w := serve(a, deviceRequest(d.Token, string(body)))
		var got response
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("heartbeat failed: %d %v %s", w.Code, err, w.Body.String())
		}
		if got.Policy == nil || got.Policy.Validate() != nil || got.Policy.Paused != paused || len(got.Policy.Weekdays) != 7 || got.Timezone != "Europe/Oslo" {
			t.Fatalf("missing or invalid cached policy: %+v", got)
		}
		if got.Policy.DailyQuotaSeconds != 1800 || got.QuotaSeconds != 900 || got.RemainingSeconds != 840 || got.Policy.QuotaAt(now) != 900 || got.Policy.BonusDate != "2026-10-28" {
			t.Fatalf("snapshot and current quota disagree: %+v", got)
		}
		thursday := now.AddDate(0, 0, 1)
		friday := now.AddDate(0, 0, 2)
		if got.Policy.Allows(thursday) || !got.Policy.Allows(friday) || got.Policy.QuotaAt(friday) != 1800 {
			t.Fatal("snapshot lost disabled day, inherited quota or bonus expiry")
		}
		if (got.Action == "lock") != paused || got.PolicyVersion == 0 {
			t.Fatal("server decision lost current pause or version")
		}
	}
}

func TestHeartbeatPublishesReducedQuotaToCurrentAndOlderClients(t *testing.T) {
	a := securedApplication(t)
	d := enrolledDevice(t, a, "child", "pc")
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	a.service.now = func() time.Time { return now }
	a.service.location = time.UTC
	if err := a.service.setUserQuota(d.User, 600); err != nil {
		t.Fatal(err)
	}
	if err := a.service.setUserWarningOnly(d.User, true); err != nil {
		t.Fatal(err)
	}
	if err := a.service.adjustBonusMinutes(d.User, -15); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		version string
		quota   int
		bonus   int
	}{
		{"2026.12.22.1", 0, -900},
		{"2026.12.21.1", 1, 0},
	} {
		body, err := json.Marshal(heartbeat{User: d.User, DeviceID: d.DeviceID, ClientVersion: test.version})
		if err != nil {
			t.Fatal(err)
		}
		w := serve(a, deviceRequest(d.Token, string(body)))
		var got response
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("heartbeat: %d %v %s", w.Code, err, w.Body.String())
		}
		if got.Action != "lock" || got.Reason != "quota" || got.Unlimited || got.QuotaSeconds != test.quota ||
			got.RemainingSeconds != 0 || got.Policy == nil || !got.Policy.WarningOnly ||
			got.Policy.BonusSeconds != test.bonus || got.Policy.QuotaAt(now) != test.quota ||
			got.Policy.QuotaAt(now.AddDate(0, 0, 1)) != 600 {
			t.Fatalf("client %s: %+v, policy=%+v", test.version, got, got.Policy)
		}
	}
}
