package sample

import (
	"math/rand"
	"syscall"
	"time"
)

var startedUnix, startedMs = time.Now().Unix(), time.Now().UnixMilli()

func named(at time.Time) {
	nowSec, now_seconds, secondsNow, epoch := at.Unix(), at.Unix(), at.Unix(), at.Unix()
	nowMs, nowMillis, millisecondsNow := at.UnixMilli(), at.UnixMilli(), at.UnixMilli()
	nowUs, nowMicros, µs := at.UnixMicro(), at.UnixMicro(), at.UnixMicro()
	nowNs, nowNANO, NS := at.UnixNano(), at.UnixNano(), at.UnixNano()

	_, _, _, _, _ = nowSec, now_seconds, secondsNow, epoch, nowMs
	_, _, _, _, _ = nowMillis, millisecondsNow, nowUs, nowMicros, µs
	_, _, _ = nowNs, nowNANO, NS

	msSinceEpoch, usNow, start_ns_total := at.UnixMilli(), at.UnixMicro(), at.UnixNano()
	nowms, unixtime, microserviceEpoch := at.UnixMilli(), at.Unix(), at.Unix()

	_, _, _, _, _, _ = msSinceEpoch, usNow, start_ns_total, nowms, unixtime, microserviceEpoch
}

type record struct {
	created int64
	name    string
}

func others(at time.Time, r *record, value syscall.Timespec) (int64, int64) {
	r.created = at.Unix()
	*r = record{created: at.Unix()}

	created := time.Unix(1, 0)
	elapsed := at.Unix() - created.Unix()
	sec, nsec := value.Unix()
	hours := at.Unix() / 3600
	hash := int64(len(r.name))
	hash ^= at.UnixNano()
	hash += at.UnixNano()
	_ = at.Unix()

	return elapsed + sec + nsec, hours + hash
}

// One letter is for a few lines, and these numbers are not used as times.

func numbers(at time.Time) {
	t, t1 := at.Unix(), at.UnixNano()
	seed, requestID := at.UnixNano(), at.UnixNano()
	fileSuffix, got, want := at.Unix(), at.Unix(), at.Unix()

	rand.Seed(seed)

	_, _, _, _, _, _ = t, t1, requestID, fileSuffix, got, want
}
