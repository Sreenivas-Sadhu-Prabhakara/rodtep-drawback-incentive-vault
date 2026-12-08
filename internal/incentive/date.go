package incentive

import (
	"fmt"
	"time"
)

// Date is a calendar date, "2026-12-08". The empty string means "not
// recorded". Dates carry no time of day and no zone: a scrip valid until a
// date is valid through the whole of that date.
type Date string

const dateLayout = "2006-01-02"

// ParseDate checks the layout and returns the date.
func ParseDate(s string) (Date, error) {
	if s == "" {
		return "", nil
	}
	if _, err := time.Parse(dateLayout, s); err != nil {
		return "", fmt.Errorf("%q is not a date in the form YYYY-MM-DD", s)
	}
	return Date(s), nil
}

// DateOf is the calendar date of t.
func DateOf(t time.Time) Date { return Date(t.Format(dateLayout)) }

// Today is the date on this machine's clock.
func Today() Date { return DateOf(time.Now()) }

// IsZero is true for a date that was not recorded.
func (d Date) IsZero() bool { return d == "" }

// Valid is true for a recorded date in the right layout.
func (d Date) Valid() bool {
	_, err := time.Parse(dateLayout, string(d))
	return err == nil
}

func (d Date) t() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

// AddDays moves the date by n days.
func (d Date) AddDays(n int) Date { return DateOf(d.t().AddDate(0, 0, n)) }

// AddMonths moves the date by n calendar months, holding the day of the month
// and clamping it to the end of a shorter month: 31 January plus one month is
// 28 (or 29) February, never 2 or 3 March.
func (d Date) AddMonths(n int) Date {
	t := d.t()
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > last {
		day = last
	}
	return DateOf(time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC))
}

// DaysUntil is the number of whole days from d to other: positive when other
// is later.
func (d Date) DaysUntil(other Date) int {
	return int(other.t().Sub(d.t()).Hours() / 24)
}

// Before reports whether d is strictly earlier than other.
func (d Date) Before(other Date) bool { return d.t().Before(other.t()) }
