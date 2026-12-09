package model

import (
	"fmt"
	"time"
)

// SchoolZone is the school's time zone (Asia/Jakarta, UTC+7, no daylight
// saving). Class dates are days in it, and a class's state changes at its
// midnight.
var SchoolZone = time.FixedZone("WIB", 7*60*60)

// Class states (PRD p.6), derived from the dates, never stored.
const (
	ClassUpcoming = "upcoming"
	ClassActive   = "active"
	ClassEnded    = "ended"
)

// SchoolDay is the day t falls on in the school's time zone, as midnight
// UTC (how a DATE column reads back).
func SchoolDay(t time.Time) time.Time {
	y, m, d := t.In(SchoolZone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ClassState is Upcoming before the start date, Ended after the end date,
// and Active from the start date to the end date, both included.
func ClassState(start, end, now time.Time) string {
	today := SchoolDay(now)
	switch {
	case today.Before(DateOnly(start)):
		return ClassUpcoming
	case today.After(DateOnly(end)):
		return ClassEnded
	}
	return ClassActive
}

// DateOnly drops the time of a date read from the database (or parsed from
// "2006-01-02"), keeping its calendar day.
func DateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// FormatDate renders a class date as the API sends it: "2026-12-08".
func FormatDate(t time.Time) string { return DateOnly(t).Format(time.DateOnly) }

// ClassCode is how a class number is shown: CLS-0001.
func ClassCode(n int) string { return fmt.Sprintf("CLS-%04d", n) }
