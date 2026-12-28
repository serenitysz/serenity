package sample

import "testing"

// Tests are clearer with the values in place.
func TestStart(t *testing.T) {
	for _, state := range []string{"finished", "waiting"} {
		j := job{State: state}

		if start(&j); j.State == "finished" {
			t.Error("finished")
		}
	}

	if (job{State: "finished"}).isActive() {
		t.Error("finished")
	}
}
