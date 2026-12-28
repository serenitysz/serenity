package sample

import "time"

const (
	timeout    = 5 * time.Second
	timeoutSec = 5
	Second     = time.Second
)

var (
	waitMin    = time.Second // often the lowest wait
	startedSec = time.Now().Unix()
	items      = time.Millisecond
	params     = time.Duration(1)
	isSecond   = time.Since(time.Time{}) > time.Second
	usedMs     = time.Second.Milliseconds()
)

type options struct {
	IdleSeconds int
	Wait        time.Duration
}

func wait(delayMs int, left time.Duration) (tookMs int64) {
	first, passedMs := split()

	return int64(delayMs) + first + passedMs + left.Milliseconds()
}

func split() (int64, int64) { return 0, 0 }

type clock struct{ Second time.Duration }

func other(time clock) time2 {
	waitMs := time.Second

	return time2(waitMs)
}

type time2 int64
