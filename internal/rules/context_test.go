package rules

import "testing"

var packed string // so that the compiler cannot leave the text on the stack

func TestPackContext2(t *testing.T) {
	for _, want := range [][2]string{{"42", "Handle"}, {"42", ""}, {"", "Handle"}, {"", ""}} {
		first, second := SplitContext2(PackContext2(want[0], want[1]))
		if got := [2]string{first, second}; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	number := "0x7fffffff"
	if n := testing.AllocsPerRun(10, func() { packed = PackContext2(number, "") }); n != 0 {
		t.Errorf("%v allocations for a number outside of a function", n)
	}
}
