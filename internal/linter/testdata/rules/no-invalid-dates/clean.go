package sample

import "time"

var (
	leap    = time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	second  = time.Date(2016, 12, 31, 23, 59, 60, 0, time.UTC)
	past    = time.Date(-44, time.March, 15, 0, 0, 0, 0, time.UTC)
	noon    = time.Date(0, 0, 0, 12, 0, 0, 0, time.UTC)
	started = time.Date(1, 1, 1, 0, 0, 0, 999_999_999, time.Local)
)

func lastDay(year int, m time.Month) time.Time {
	return time.Date(year, m+1, 0, 0, 0, 0, 0, time.UTC)
}

func anyFebruary(year int) time.Time {
	return time.Date(year, time.February, 29, 0, 0, 0, 0, time.UTC)
}

type calendar struct{}

func (calendar) Date(y, m, d, h, min, s, ns int, loc *time.Location) {}

func other(time calendar) {
	time.Date(2026, 13, 32, 25, 61, 61, 0, nil)
}

func endOfFebruary(year int) time.Time {
	return time.Date(year, time.March, 0, 0, 0, 0, 0, time.UTC)
}
