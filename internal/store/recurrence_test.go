package store_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// The generator is the whole feature: everything downstream just stores what it
// returns. These cases are the cadences the tool was actually asked for.
func TestRecurrenceExpandsTheCadences(t *testing.T) {
	base := store.Recurrence{
		StartsOn: day("2026-09-01"), // a Tuesday
		EndsOn:   day("2026-09-30"),
		// A zone with no DST transition in range, so these cases test the
		// calendar rules and TestRecurrenceHoldsLocalTimeAcrossDST tests the clock.
		TimeOfDay: "09:00", Timezone: "UTC",
	}
	with := func(mut func(*store.Recurrence)) store.Recurrence {
		r := base
		mut(&r)
		return r
	}

	cases := []struct {
		name  string
		rule  store.Recurrence
		want  int
		first string
		last  string
	}{
		{
			name:  "daily",
			rule:  with(func(r *store.Recurrence) { r.Frequency = "daily"; r.Step = 1 }),
			want:  30,
			first: "2026-09-01", last: "2026-09-30",
		},
		{
			name:  "every third day",
			rule:  with(func(r *store.Recurrence) { r.Frequency = "daily"; r.Step = 3 }),
			want:  10,
			first: "2026-09-01", last: "2026-09-28",
		},
		{
			name: "weekdays only",
			rule: with(func(r *store.Recurrence) {
				r.Frequency = "weekly"
				r.Step = 1
				r.Weekdays = []int{1, 2, 3, 4, 5}
			}),
			want:  22,
			first: "2026-09-01", last: "2026-09-30",
		},
		{
			name: "every Tuesday",
			rule: with(func(r *store.Recurrence) {
				r.Frequency = "weekly"
				r.Step = 1
				r.Weekdays = []int{2}
			}),
			want:  5,
			first: "2026-09-01", last: "2026-09-29",
		},
		{
			name: "every other Tuesday",
			rule: with(func(r *store.Recurrence) {
				r.Frequency = "weekly"
				r.Step = 2
				r.Weekdays = []int{2}
			}),
			want:  3,
			first: "2026-09-01", last: "2026-09-29",
		},
		{
			name: "monthly on the 1st",
			rule: with(func(r *store.Recurrence) {
				r.Frequency = "monthly"
				r.Step = 1
				r.EndsOn = day("2026-12-31")
			}),
			want:  4,
			first: "2026-09-01", last: "2026-12-01",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.rule.Occurrences()
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tc.want {
				t.Fatalf("want %d occurrences, got %d (%s .. %s)",
					tc.want, len(got), got[0].Format("2006-01-02"),
					got[len(got)-1].Format("2006-01-02"))
			}
			if f := got[0].Format("2006-01-02"); f != tc.first {
				t.Errorf("first: want %s, got %s", tc.first, f)
			}
			if l := got[len(got)-1].Format("2006-01-02"); l != tc.last {
				t.Errorf("last: want %s, got %s", tc.last, l)
			}
			for _, o := range got {
				if o.Hour() != 9 || o.Minute() != 0 {
					t.Fatalf("%s is not at 09:00", o)
				}
			}
		})
	}
}

// "Every other Tuesday" must alternate on the calendar week, not on whatever
// day the series was created, or two series a day apart would disagree about
// which Tuesdays are "the other" ones.
func TestEveryOtherWeekCountsCalendarWeeks(t *testing.T) {
	r := store.Recurrence{
		Frequency: "weekly", Step: 2, Weekdays: []int{2},
		StartsOn:  day("2026-09-02"), // the Wednesday AFTER the first Tuesday
		EndsOn:    day("2026-09-30"),
		TimeOfDay: "09:00", Timezone: "UTC",
	}
	got, err := r.Occurrences()
	if err != nil {
		t.Fatal(err)
	}
	// Week of 31 Aug is cycle 0 but its Tuesday (1 Sep) precedes the start;
	// the next cycle is the week of 14 Sep.
	want := []string{"2026-09-15", "2026-09-29"}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %d occurrences", want, len(got))
	}
	for i, w := range want {
		if g := got[i].Format("2006-01-02"); g != w {
			t.Errorf("occurrence %d: want %s, got %s", i, w, g)
		}
	}
}

// Daily office hours at 9am must still be at 9am after the clocks change. This
// is the reason the series carries an IANA zone rather than an offset.
func TestRecurrenceHoldsLocalTimeAcrossDST(t *testing.T) {
	r := store.Recurrence{
		Frequency: "daily", Step: 1,
		StartsOn: day("2026-10-30"), EndsOn: day("2026-11-03"),
		TimeOfDay: "09:00", Timezone: "America/New_York",
	}
	got, err := r.Occurrences()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("want 5 occurrences, got %d", len(got))
	}
	offsets := map[string]bool{}
	for _, o := range got {
		if o.Hour() != 9 {
			t.Errorf("%s drifted off 09:00 local", o)
		}
		_, off := o.Zone()
		offsets[o.Format("-0700")] = true
		_ = off
	}
	// US DST ended on 1 November 2026, so the run must span two UTC offsets --
	// proof the times were built in the zone rather than at a fixed offset.
	if len(offsets) != 2 {
		t.Fatalf("expected the run to cross a DST boundary, saw offsets %v", offsets)
	}
}

// A monthly series on the 31st means the 31st. Silently moving it to the 28th
// of February would be a different meeting on a different day.
func TestMonthlySkipsShortMonths(t *testing.T) {
	r := store.Recurrence{
		Frequency: "monthly", Step: 1,
		StartsOn: day("2026-01-31"), EndsOn: day("2026-05-31"),
		TimeOfDay: "09:00", Timezone: "UTC",
	}
	got, err := r.Occurrences()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-01-31", "2026-03-31", "2026-05-31"}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i, w := range want {
		if g := got[i].Format("2006-01-02"); g != w {
			t.Errorf("occurrence %d: want %s, got %s", i, w, g)
		}
	}
}

func TestRecurrenceRejectsNonsense(t *testing.T) {
	ok := store.Recurrence{
		Frequency: "daily", Step: 1,
		StartsOn: day("2026-09-01"), EndsOn: day("2026-09-30"),
		TimeOfDay: "09:00", Timezone: "UTC",
	}
	cases := []struct {
		name string
		mut  func(*store.Recurrence)
		want string
	}{
		{"unknown frequency", func(r *store.Recurrence) { r.Frequency = "fortnightly" }, "frequency must be"},
		{"zero interval", func(r *store.Recurrence) { r.Step = 0 }, "interval must be"},
		{"end before start", func(r *store.Recurrence) { r.EndsOn = day("2026-08-01") }, "end date cannot be"},
		{"weekly with no days", func(r *store.Recurrence) { r.Frequency = "weekly" }, "needs at least one weekday"},
		{"weekday out of range", func(r *store.Recurrence) { r.Frequency = "weekly"; r.Weekdays = []int{9} }, "weekdays are 1"},
		{"unknown zone", func(r *store.Recurrence) { r.Timezone = "Mars/Olympus" }, "unknown timezone"},
		{"bad clock", func(r *store.Recurrence) { r.TimeOfDay = "9am" }, "HH:MM"},
		{"absurd run", func(r *store.Recurrence) { r.EndsOn = day("2036-09-01") }, "the limit is"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ok
			tc.mut(&r)
			_, err := r.Occurrences()
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error about %q, got %v", tc.want, err)
			}
		})
	}
}
