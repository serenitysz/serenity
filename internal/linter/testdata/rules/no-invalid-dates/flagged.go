package sample

import "time"

var (
	month    = time.Date(2026, 13, 1, 0, 0, 0, 0, time.UTC)               // want `there is no month 13, so time.Date gives another date`
	day      = time.Date(2026, 11, 31, 0, 0, 0, 0, time.UTC)              // want `there is no day 31 in November, so time.Date gives another date`
	february = time.Date(2025, time.February, 29, 0, 0, 0, 0, time.UTC)   // want `there is no day 29 in February, so time.Date gives another date`
	clock    = time.Date(2026, 1, 1, 24, 60, 61, 1_000_000_000, time.UTC) // want `there is no hour 24, so time.Date gives another date` `there is no minute 60, so time.Date gives another date` `there is no second 61, so time.Date gives another date` `there is no nanosecond 1000000000, so time.Date gives another date`
	zeros    = time.Date(2026, 0, 0, 0, 0, 0, 0, time.UTC)                // want `there is no month 0, so time.Date gives another date` `there is no day 0, so time.Date gives another date`
	both     = time.Date(2026, 14, 30, 0, 0, 0, 0, time.UTC)              // want `there is no month 14, so time.Date gives another date`
	negative = time.Date(2026, 1, -1, 0, 0, 0, 0, time.UTC)               // want `there is no day -1 in January, so time.Date gives another date`
	december = time.Date(2026, time.December, 0, 0, 0, 0, 0, time.UTC)    // want `there is no day 0 in December, so time.Date gives another date`
	nowhere  = time.Date(2026, 1, 1, 0, 0, 0, 0, nil)                     // want `time.Date panics when the location is nil; use time.UTC or time.Local`
)

func each(year int, m time.Month) time.Time {
	if m == time.April {
		return time.Date(year, time.April, 31, 0, 0, 0, 0, time.UTC) // want `there is no day 31 in April, so time.Date gives another date`
	}

	return time.Date(year, m, 32, 0, 0, 0, 0, time.UTC) // want `there is no day 32, so time.Date gives another date`
}
