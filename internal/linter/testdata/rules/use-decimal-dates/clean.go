package sample

import "time"

var (
	plain   = time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)
	padded  = time.Date(2026, 07, 01, 00, 00, 00, 000, time.UTC)
	named   = time.Date(2026, time.July, 1, 0, 0, 0, 1_000, time.UTC)
	nanos   = time.Date(2026, 1, 1, 0, 0, 0, 5e8, time.UTC)
	before  = time.Date(-44, 3, 15, 0, 0, 0, 0, time.UTC)
	another = time.Unix(010, 0x1)
)

type calendar struct{}

func (calendar) Date(y, m, d, h, min, s, ns int, loc *time.Location) {}

func shadowed(time calendar) {
	time.Date(2026, 010, 1, 0, 0, 0, 0, nil)
}
