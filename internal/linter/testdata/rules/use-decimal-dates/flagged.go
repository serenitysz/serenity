package sample

import "time"

var (
	octalMonth = time.Date(2026, 010, 12, 0, 0, 0, 0, time.UTC)    // want `010 is octal and means 8; write 8, or the digits without the zero`
	octalDay   = time.Date(2026, 1, 0_12, 0, 0, 0, 0, time.UTC)    // want `0_12 is octal and means 10; write 10, or the digits without the zero`
	letter     = time.Date(2026, 0o7, 1, 0, 0, 0, 0, time.UTC)     // want `0o7 is 7 in decimal digits; write it so`
	hex        = time.Date(0x7EA, 1, 0b11, 0xB, 0, 0, 0, time.UTC) // want `0x7EA is 2026 in decimal digits; write it so` `0b11 is 3 in decimal digits; write it so` `0xB is 11 in decimal digits; write it so`
	signs      = time.Date(+2026, 1, 1, 0, 0, 0, 0, time.UTC)      // want `+2026 needs no sign`
	past       = time.Date(-0x2C, 3, 15, 0, 0, 0, 0, time.UTC)     // want `0x2C is 44 in decimal digits; write it so`
)
