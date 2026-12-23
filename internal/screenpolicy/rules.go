// Package screenpolicy contains the calendar rules shared by server and client.
package screenpolicy

import (
	"errors"
	"time"
)

const WeekdayStartReason = "weekday_start"
const WeekendStartReason = "weekend_start"

// An unconfigured weekday inherits the default quota and allows all day.
// Zero quota means unlimited; Disabled prohibits the entire calendar day.
type Weekday struct {
	Weekday      int  `json:"weekday"`
	Configured   bool `json:"configured"`
	QuotaSeconds int  `json:"quota_seconds"`
	Disabled     bool `json:"disabled"`
	StartMinute  int  `json:"start_minute"`
	EndMinute    int  `json:"end_minute"`
}

// Rules is a snapshot. A quota adjustment belongs only to BonusDate.
type Rules struct {
	DailyQuotaSeconds int  `json:"daily_quota_seconds"`
	Paused            bool `json:"paused"`
	WarningOnly       bool `json:"warning_only"`
	DailyStartMinute  int  `json:"daily_start_minute,omitempty"`
	// Legacy fields are used by older clients and saved snapshots.
	WeekdayStartHour   int       `json:"weekday_start_hour,omitempty"`
	WeekendStartMinute int       `json:"weekend_start_minute,omitempty"`
	Weekdays           []Weekday `json:"weekdays"`
	BonusSeconds       int       `json:"bonus_seconds"`
	BonusDate          string    `json:"bonus_date"`
}

func ValidateWeekdays(days []Weekday) error {
	seen := [7]bool{}
	for _, day := range days {
		if day.Weekday < 0 || day.Weekday > 6 || seen[day.Weekday] {
			return errors.New("invalid or duplicate weekday")
		}
		seen[day.Weekday] = true
		if day.Configured && (day.QuotaSeconds < 0 || day.QuotaSeconds > 86400 || day.StartMinute < 0 || day.StartMinute > 1439 || day.EndMinute < 0 || day.EndMinute > 1440 || day.StartMinute == day.EndMinute) {
			return errors.New("invalid weekday quota or time window")
		}
	}
	return nil
}

func (r Rules) Validate() error {
	if r.DailyQuotaSeconds < 0 || r.DailyQuotaSeconds > 86400 || r.BonusSeconds < -86400 || r.BonusSeconds > 86400 {
		return errors.New("invalid policy quota or bonus")
	}
	if r.DailyStartMinute < 0 || r.DailyStartMinute >= 1440 {
		return errors.New("invalid daily start minute")
	}
	if r.WeekdayStartHour < 0 || r.WeekdayStartHour > 23 {
		return errors.New("invalid weekday start hour")
	}
	if r.WeekendStartMinute < 0 || r.WeekendStartMinute >= 1440 {
		return errors.New("invalid weekend start minute")
	}
	if _, err := time.Parse("2006-01-02", r.BonusDate); err != nil {
		return errors.New("invalid bonus date")
	}
	return ValidateWeekdays(r.Weekdays)
}

func (r Rules) Day(weekday time.Weekday) Weekday {
	for _, day := range r.Weekdays {
		if day.Weekday == int(weekday) && day.Configured {
			return day
		}
	}
	return Weekday{Weekday: int(weekday), QuotaSeconds: r.DailyQuotaSeconds, EndMinute: 1440}
}

func (r Rules) QuotaAt(at time.Time) int {
	quota := r.Day(at.Weekday()).QuotaSeconds
	if quota > 0 && at.Format("2006-01-02") == r.BonusDate {
		quota += r.BonusSeconds
	}
	return max(0, quota)
}

// UnlimitedAt uses the base quota because a daily adjustment can exhaust a finite quota.
func (r Rules) UnlimitedAt(at time.Time) bool {
	return r.Day(at.Weekday()).QuotaSeconds == 0
}

// HardStart returns the opening boundary and reason while the hard lock applies.
func (r Rules) HardStart(at time.Time) (time.Time, string) {
	minute, reason := r.WeekdayStartHour*60, WeekdayStartReason
	if at.Weekday() == time.Saturday || at.Weekday() == time.Sunday {
		minute, reason = r.WeekendStartMinute, WeekendStartReason
	}
	if r.DailyStartMinute != 0 {
		minute = r.DailyStartMinute
	}
	if at.Hour()*60+at.Minute() >= minute {
		return time.Time{}, ""
	}
	return time.Date(at.Year(), at.Month(), at.Day(), minute/60, minute%60, 0, 0, at.Location()), reason
}

func (r Rules) Allows(at time.Time) bool {
	if _, reason := r.HardStart(at); reason != "" {
		return false
	}
	day := r.Day(at.Weekday())
	if day.Disabled {
		return false
	}
	minute := at.Hour()*60 + at.Minute()
	if day.StartMinute < day.EndMinute && minute >= day.StartMinute && minute < day.EndMinute {
		return true
	}
	if day.StartMinute > day.EndMinute && minute >= day.StartMinute {
		return true
	}
	previous := r.Day((at.Weekday() + 6) % 7)
	return !previous.Disabled && previous.StartMinute > previous.EndMinute && minute < previous.EndMinute
}

func MidnightAfter(at time.Time) time.Time {
	return time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, at.Location())
}

// Walk actual minute boundaries to handle missing and repeated DST times.
// A weekly schedule repeats within eight calendar days.
func (r Rules) NextState(at time.Time, allowed bool) time.Time {
	until := at.AddDate(0, 0, 8)
	for candidate := at.Truncate(time.Minute).Add(time.Minute); !candidate.After(until); candidate = candidate.Add(time.Minute) {
		if r.Allows(candidate) == allowed {
			return candidate
		}
	}
	return time.Time{}
}
