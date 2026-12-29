package rules

import (
	"math/rand/v2"
	"testing"
	"time"
)

func TestDay(t *testing.T) {
	t.Parallel()

	start := time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC)
	if day := dayOf(start); day != 1 || day.String() != "0000-01-01" {
		t.Errorf("the first day is %d, %s", day, day)
	}

	rng := rand.New(rand.NewPCG(1, 2))

	for range 10_000 {
		n := rng.IntN(10_000 * 365)
		date := start.AddDate(0, 0, n)

		day := ParseDay(date.Format(time.DateOnly))
		if day != Day(n+1) || day.String() != date.Format(time.DateOnly) {
			t.Fatalf("%s is the day %d, which is %s, want %d", date, day, day, n+1)
		}

		// All of the day in UTC, wherever the clock is.
		moment := date.Add(time.Duration(rng.Int64N(int64(24 * time.Hour)))).In(time.FixedZone("", rng.IntN(86_400)-43_200))
		if dayOf(moment) != day {
			t.Fatalf("%s is in the day %s, want %s", moment, dayOf(moment), day)
		}
	}

	before := time.Now().UTC().Format(time.DateOnly)
	if today := Today().String(); today < before || today > time.Now().UTC().Format(time.DateOnly) {
		t.Errorf("today is %s, want %s", today, before)
	}
}

func TestParseDay_OtherTexts(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"", "2027", "2027-3-1", "27-03-01", "2027-02-29", "2027-13-01", "2027-00-10", "2027-03-00", "2027/03/01",
		"01-03-2027", "2027-03-01T00", " 2027-03-01", "2027-03-01 ", "12027-03-01", "-2027-03-01", "+2027-03-01",
		"2027-03-1", "２０２７-03-01", "tomorrow",
	} {
		if day := ParseDay(text); day != 0 {
			t.Errorf("%q is %s", text, day)
		}
	}
}

func TestDaysHas(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		days Days
		want string // for the days 1 to 5
	}{
		{Days{}, "yyyyy"}, {Days{From: 3}, "nnyyy"}, {Days{To: 3}, "yyynn"}, {Days{From: 2, To: 4}, "nyyyn"},
		{Days{From: 3, To: 3}, "nnynn"},
	} {
		for i, want := range tt.want {
			if got := tt.days.Has(Day(i + 1)); got != (want == 'y') {
				t.Errorf("%+v has the day %d: %v", tt.days, i+1, got)
			}
		}
	}
}
