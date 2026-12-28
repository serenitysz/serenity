package sample

import (
	"flag"
	"time"
)

const pollSec = 5 * time.Second // want `"pollSec" is a time.Duration, which has no unit; drop "Sec" from its name`

var (
	retryMs, limit = time.Duration(10), 3            // want `"retryMs" is a time.Duration, which has no unit; drop "Ms" from its name`
	dayHours       time.Duration                     // want `"dayHours" is a time.Duration, which has no unit; drop "Hours" from its name`
	timeoutMsec    = flag.Duration("timeout", 0, "") // want `"timeoutMsec" is a time.Duration, which has no unit; drop "Msec" from its name`
)

type options struct {
	IdleSeconds time.Duration  // want `"IdleSeconds" is a time.Duration, which has no unit; drop "Seconds" from its name`
	WaitMins    *time.Duration // want `"WaitMins" is a time.Duration, which has no unit; drop "Mins" from its name`
}

func wait(start time.Time, delayMillis time.Duration) (tookNanos time.Duration) { // want `"delayMillis" is a time.Duration, which has no unit; drop "Millis" from its name` `"tookNanos" is a time.Duration, which has no unit; drop "Nanos" from its name`
	elapsedMicroseconds := time.Since(start)               // want `"elapsedMicroseconds" is a time.Duration, which has no unit; drop "Microseconds" from its name`
	n, leftMinutes := 1, 2*(time.Until(start)-delayMillis) // want `"leftMinutes" is a time.Duration, which has no unit; drop "Minutes" from its name`

	return elapsedMicroseconds + leftMinutes*time.Duration(n)
}

// A := only declares the names that its block does not have yet.
func reassign(leftSecs time.Duration) { // want `"leftSecs" is a time.Duration, which has no unit; drop "Secs" from its name`
	usedSecs, first := time.Second, 1 // want `"usedSecs" is a time.Duration, which has no unit; drop "Secs" from its name`
	usedSecs, second := time.Minute, 2
	leftSecs, third := time.Hour, 3

	println(usedSecs, leftSecs, first, second, third)
}
