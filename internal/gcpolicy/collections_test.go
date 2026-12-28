package gcpolicy

import (
	"runtime"
	"testing"
)

var garbage []byte

// The heap of a run is mostly garbage. Collecting whenever it has a few megabytes more than what is
// alive frees nothing that the process needs, and took a tenth of the time of a run.
func TestCollectsSeldom(t *testing.T) {
	t.Setenv("GOGC", "")
	t.Setenv("GOMEMLIMIT", "")

	Tune()

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	const megabytes = 1024
	for range megabytes {
		garbage = make([]byte, 1<<20)
	}

	runtime.ReadMemStats(&after)

	if n := after.NumGC - before.NumGC; n > megabytes/10 {
		t.Fatalf("%d collections for %d MB of garbage", n, megabytes)
	}
}

func TestPercentTo(t *testing.T) {
	const mb = 1 << 20

	for _, test := range []struct {
		size, live uint64
		want       int
	}{
		{size: 96 * mb, live: 2 * mb, want: 4700},
		{size: 96 * mb, live: 32 * mb, want: percent}, // from here on, percent is more
		{size: 96 * mb, live: 96 * mb, want: 0},
		{size: 96 * mb, live: 960 * mb, want: -90},
		{size: 1, live: 0, want: 0},
	} {
		if got := percentTo(test.size, test.live); got != test.want {
			t.Errorf("percentTo(%d, %d) = %d, want %d", test.size, test.live, got, test.want)
		}
	}
}
