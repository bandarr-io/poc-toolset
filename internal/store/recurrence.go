package store

import (
	"fmt"
	"time"
)

// maxOccurrences caps what one series may generate. Daily for a year is 366,
// which is a plausible engagement; ten years is a typo. The cap exists so a
// mistyped end date fails loudly instead of writing thousands of rows.
const maxOccurrences = 400

// Recurrence is the shape of a repeating meeting: a small subset of iCalendar
// RRULE. Frequency and Step give "every N days/weeks/months"; Weekdays picks
// which days within a weekly cycle, so "weekdays only" and "every other
// Tuesday" are the same rule with different arguments.
type Recurrence struct {
	Frequency string // daily, weekly, monthly
	Step      int    // every N periods; 1 is every period
	Weekdays  []int  // ISO weekday numbers, 1 = Monday .. 7 = Sunday. Weekly only.
	StartsOn  time.Time
	EndsOn    time.Time
	TimeOfDay string // "15:04"
	Timezone  string // IANA name
}

// Occurrences expands the rule into the concrete local timestamps it covers.
// Times are built in the series' own zone so "9am daily" stays 9am across a
// daylight-saving boundary, which a fixed UTC offset cannot express.
func (r Recurrence) Occurrences() ([]time.Time, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(r.Timezone)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", r.Timezone)
	}
	clock, err := time.Parse("15:04", r.TimeOfDay)
	if err != nil {
		return nil, fmt.Errorf("time_of_day must be HH:MM")
	}

	at := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(),
			clock.Hour(), clock.Minute(), 0, 0, loc)
	}

	start := dateOnly(r.StartsOn)
	end := dateOnly(r.EndsOn)
	var out []time.Time

	switch r.Frequency {
	case "daily":
		for day := start; !day.After(end); day = day.AddDate(0, 0, r.Step) {
			out = append(out, at(day))
		}
	case "weekly":
		wanted := map[int]bool{}
		for _, d := range r.Weekdays {
			wanted[d] = true
		}
		// Cycles are measured from the Monday of the starting week, so
		// "every other Tuesday" lands on alternating weeks rather than
		// alternating from whichever day the series happens to begin.
		firstMonday := start.AddDate(0, 0, -(isoWeekday(start) - 1))
		for week := 0; ; week++ {
			monday := firstMonday.AddDate(0, 0, 7*week*r.Step)
			if monday.After(end) {
				break
			}
			for offset := range 7 {
				day := monday.AddDate(0, 0, offset)
				if day.Before(start) || day.After(end) || !wanted[isoWeekday(day)] {
					continue
				}
				out = append(out, at(day))
			}
		}
	case "monthly":
		// Months short of the starting day are skipped rather than clamped:
		// a series set to the 31st means the 31st, and silently moving it to
		// the 28th of February would be a different meeting.
		for month := 0; ; month++ {
			day := start.AddDate(0, month*r.Step, 0)
			if day.After(end) {
				break
			}
			if day.Day() != start.Day() {
				continue
			}
			out = append(out, at(day))
		}
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("that pattern produces no meetings between %s and %s",
			start.Format("2 Jan 2006"), end.Format("2 Jan 2006"))
	}
	if len(out) > maxOccurrences {
		return nil, fmt.Errorf("that pattern produces %d meetings; the limit is %d -- shorten the run or widen the interval",
			len(out), maxOccurrences)
	}
	return out, nil
}

func (r Recurrence) validate() error {
	if !OneOf(r.Frequency, ValidFrequency) {
		return fmt.Errorf("frequency must be one of daily, weekly, monthly")
	}
	if r.Step < 1 || r.Step > 52 {
		return fmt.Errorf("the interval must be between 1 and 52")
	}
	if dateOnly(r.EndsOn).Before(dateOnly(r.StartsOn)) {
		return fmt.Errorf("the end date cannot be before the start date")
	}
	if r.Frequency == "weekly" && len(r.Weekdays) == 0 {
		return fmt.Errorf("a weekly pattern needs at least one weekday")
	}
	for _, d := range r.Weekdays {
		if d < 1 || d > 7 {
			return fmt.Errorf("weekdays are 1 (Monday) to 7 (Sunday), got %d", d)
		}
	}
	return nil
}

// dateOnly drops the clock, so arithmetic happens on calendar days rather than
// on instants that a zone change could push across midnight.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// isoWeekday returns 1 for Monday through 7 for Sunday; Go's Weekday is 0 for
// Sunday, which sorts the week in the wrong place for a business calendar.
func isoWeekday(t time.Time) int {
	if d := int(t.Weekday()); d != 0 {
		return d
	}
	return 7
}
