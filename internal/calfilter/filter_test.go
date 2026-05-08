package calfilter

import (
	"testing"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

func TestNormalizeCalendarName(t *testing.T) {
	cases := map[string]string{
		"Work":      "work",
		"  Work  ":  "work",
		"":          "",
		"   ":       "",
		"PERSONAL!": "personal!",
	}
	for in, want := range cases {
		if got := NormalizeCalendarName(in); got != want {
			t.Errorf("NormalizeCalendarName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilterRecurring(t *testing.T) {
	events := []calendar.Event{
		{ID: "1", Recurring: false},
		{ID: "2", Recurring: true},
		{ID: "3", Recurring: false},
	}
	got := FilterRecurring(events)
	if len(got) != 2 {
		t.Fatalf("expected 2 events, got %d", len(got))
	}
	for _, e := range got {
		if e.Recurring {
			t.Errorf("FilterRecurring left a recurring event in: %+v", e)
		}
	}
}

func TestFilterRecurring_NoneRecurring_ReturnsSameSlice(t *testing.T) {
	events := []calendar.Event{{ID: "1"}, {ID: "2"}}
	got := FilterRecurring(events)
	if &events[0] != &got[0] {
		t.Errorf("expected same backing array when nothing to drop")
	}
}

func TestFilterExcludedCalendars(t *testing.T) {
	events := []calendar.Event{
		{ID: "1", Calendar: "Work"},
		{ID: "2", Calendar: "Personal"},
		{ID: "3", Calendar: "  WORK "},
	}
	got := FilterExcludedCalendars(events, []string{"work"})
	if len(got) != 1 {
		t.Fatalf("expected 1 event, got %d", len(got))
	}
	if got[0].ID != "2" {
		t.Errorf("expected event 2 to remain, got %q", got[0].ID)
	}
}

func TestFilterIncludedCalendars(t *testing.T) {
	events := []calendar.Event{
		{ID: "1", Calendar: "Work"},
		{ID: "2", Calendar: "Personal"},
	}
	got := FilterIncludedCalendars(events, []string{"work"})
	if len(got) != 1 || got[0].ID != "1" {
		t.Errorf("expected only event 1 to remain, got %+v", got)
	}
}

func TestAttendeeMatches(t *testing.T) {
	e := calendar.Event{
		Organizer: "Alice <alice@example.com>",
		Attendees: []calendar.Attendee{
			{Name: "Bob", Email: "bob@example.com"},
		},
	}
	for _, q := range []string{"alice", "BOB", "  bob@", "Alice"} {
		if !AttendeeMatches(e, q) {
			t.Errorf("expected match for %q", q)
		}
	}
	if AttendeeMatches(e, "carol") {
		t.Errorf("did not expect match for 'carol'")
	}
	if AttendeeMatches(e, "") {
		t.Errorf("did not expect match for empty query")
	}
}

func TestEndOfDayIfMidnight(t *testing.T) {
	loc := time.UTC
	midnight := time.Date(2026, 5, 8, 0, 0, 0, 0, loc)
	got := EndOfDayIfMidnight(midnight)
	if got.Hour() != 23 || got.Minute() != 59 || got.Second() != 59 {
		t.Errorf("EndOfDayIfMidnight(midnight) = %v, want 23:59:59", got)
	}
	noon := time.Date(2026, 5, 8, 12, 0, 0, 0, loc)
	if !EndOfDayIfMidnight(noon).Equal(noon) {
		t.Errorf("EndOfDayIfMidnight(noon) should be unchanged")
	}
}

func TestStartOfDay(t *testing.T) {
	loc := time.UTC
	noon := time.Date(2026, 5, 8, 12, 30, 45, 0, loc)
	got := StartOfDay(noon)
	if got.Hour() != 0 || got.Minute() != 0 {
		t.Errorf("StartOfDay = %v, want 00:00", got)
	}
	if got.Day() != 8 {
		t.Errorf("StartOfDay changed the day: %v", got)
	}
}
