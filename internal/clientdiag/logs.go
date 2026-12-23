package clientdiag

import "time"

const MaxLogBytes = 128 << 10

func Day(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}

func OldestDay(at time.Time) string {
	return Day(at.UTC().AddDate(0, 0, -6))
}
