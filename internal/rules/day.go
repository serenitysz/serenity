package rules

import "time"

// Day is a day of the calendar, in UTC. The first one of the year 0 is 1, and 0 is none.
type Day uint32

const (
	secondsPerDay = 24 * 60 * 60
	// dayZero is the day before the first one, in seconds since 1970.
	dayZero = -62_167_305_600
)

// Today returns the day that it is now.
func Today() Day { return dayOf(time.Now()) }

func dayOf(t time.Time) Day { return Day((t.Unix() - dayZero) / secondsPerDay) }

// ParseDay reads a day such as 2027-03-01. It returns 0 for any other text.
func ParseDay(text string) Day {
	t, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return 0
	}

	return dayOf(t)
}

// String returns the day as ParseDay reads it.
func (d Day) String() string {
	return time.Unix(int64(d)*secondsPerDay+dayZero, 0).UTC().Format(time.DateOnly)
}

// Days are those from one to another, or up to any with 0 as the last one.
type Days struct{ From, To Day }

// Has reports whether a day is one of them.
func (d Days) Has(day Day) bool { return d.From <= day && (d.To == 0 || day <= d.To) }
