package sample

import "time"

var started = time.Now().Unix() // want `"started" is in seconds; say so in its name, such as "startedSec"`

func times(at time.Time, expires int64) {
	now := time.Now().Unix()                                 // want `"now" is in seconds; say so in its name, such as "nowSec"`
	created, updated := at.UnixMilli(), at.UTC().UnixMicro() // want `"created" is in milliseconds; say so in its name, such as "createdMs"` `"updated" is in microseconds; say so in its name, such as "updatedUs"`
	var deadline int64 = (at.UnixNano())                     // want `"deadline" is in nanoseconds; say so in its name, such as "deadlineNs"`
	expires = at.Unix()                                      // want `"expires" is in seconds; say so in its name, such as "expiresSec"`

	stamp := uint32(at.Unix())                        // want `"stamp" is in seconds; say so in its name, such as "stampSec"`
	later, sooner := at.Unix()+60, at.Unix()-5        // want `"later" is in seconds; say so in its name, such as "laterSec"` `"sooner" is in seconds; say so in its name, such as "soonerSec"`
	double := float64((at.Add(time.Hour).UnixNano())) // want `"double" is in nanoseconds; say so in its name, such as "doubleNs"`

	_, _, _, _, _, _, _, _ = now, created, updated, deadline, expires, stamp, later, sooner
	_ = double

	if at.IsZero() {
		now = at.Unix()
	}

	func() {
		now := at.Unix()  // want `"now" is in seconds; say so in its name, such as "nowSec"`
		now2 := at.Unix() // want `"now2" is in seconds; say so in its name, such as "now2Sec"`
		_, _ = now, now2
	}()
}

// A unit that is not the one of the method does not help.

func wrongUnits(at time.Time) {
	createdMs := at.Unix()          // want `"createdMs" is in seconds; say so in its name, such as "createdSec"`
	createdSec := at.UnixMilli()    // want `"createdSec" is in milliseconds; say so in its name, such as "createdMs"`
	createdNs := at.UnixMicro()     // want `"createdNs" is in microseconds; say so in its name, such as "createdUs"`
	createdUs := at.UnixNano()      // want `"createdUs" is in nanoseconds; say so in its name, such as "createdNs"`
	createdSeconds := at.UnixNano() // want `"createdSeconds" is in nanoseconds; say so in its name, such as "createdNs"`
	_, _, _, _, _ = createdMs, createdSec, createdNs, createdUs, createdSeconds

	ms, seconds, epoch := at.Unix(), at.UnixNano(), at.UnixMilli() // want `"ms" is in seconds; say so in its name, such as "sec"` `"seconds" is in nanoseconds; say so in its name, such as "ns"` `"epoch" is in milliseconds; say so in its name, such as "epochMs"`
	_, _, _ = ms, seconds, epoch
}

// Unix time is in seconds, unless the name says something else too.

func twoUnits(at time.Time) {
	createdMsec := at.Unix()                    // want `"createdMsec" is in seconds; say so in its name, such as "createdSec"`
	unixMs, epochMillis := at.Unix(), at.Unix() // want `"unixMs" is in seconds; say so in its name, such as "unixSec"` `"epochMillis" is in seconds; say so in its name, such as "epochSec"`
	unixNano := at.Unix()                       // want `"unixNano" is in seconds; say so in its name, such as "unixSec"`
	millisSinceEpoch := at.Unix()               // want `"millisSinceEpoch" is in seconds; say so in its name, such as "secSinceEpoch"`
	createdNanosec := at.UnixMilli()            // want `"createdNanosec" is in milliseconds; say so in its name, such as "createdMs"`
	_, _, _, _, _, _ = createdMsec, unixMs, epochMillis, unixNano, millisSinceEpoch, createdNanosec

	unix_ms, created_at := at.Unix(), at.UnixNano() // want `"unix_ms" is in seconds; say so in its name, such as "unix_sec"` `"created_at" is in nanoseconds; say so in its name, such as "created_at_ns"`
	EPOCH_MS, STARTED := at.Unix(), at.UnixMilli()  // want `"EPOCH_MS" is in seconds; say so in its name, such as "EPOCH_SEC"` `"STARTED" is in milliseconds; say so in its name, such as "STARTEDMs"`
	_, _, _, _ = unix_ms, created_at, EPOCH_MS, STARTED
}
