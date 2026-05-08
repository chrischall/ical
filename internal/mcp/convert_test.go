package mcp

import (
	"testing"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

func TestEventToJSON(t *testing.T) {
	start := time.Date(2026, 5, 8, 9, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	in := calendar.Event{
		ID:         "abc:1",
		Title:      "Standup",
		StartDate:  start,
		EndDate:    end,
		Calendar:   "Work",
		CalendarID: "cal-1",
		Status:     calendar.StatusConfirmed,
	}
	got := EventToJSON(in)
	if got.ID != "abc:1" || got.Title != "Standup" {
		t.Errorf("basic fields not copied: %+v", got)
	}
	if !got.StartDate.Equal(start) || !got.EndDate.Equal(end) {
		t.Errorf("dates not copied: %+v", got)
	}
	if got.Status != "confirmed" {
		t.Errorf("status = %q, want confirmed", got.Status)
	}
}

func TestEventsToJSON_Empty(t *testing.T) {
	got := EventsToJSON(nil)
	if got == nil {
		t.Errorf("expected non-nil empty slice for JSON serialization")
	}
	if len(got) != 0 {
		t.Errorf("expected length 0, got %d", len(got))
	}
}

func TestCalendarToJSON(t *testing.T) {
	in := calendar.Calendar{ID: "cal-1", Title: "Work", Source: "iCloud", Color: "#ff0000"}
	got := CalendarToJSON(in)
	if got.ID != "cal-1" || got.Name != "Work" || got.Source != "iCloud" || got.Color != "#ff0000" {
		t.Errorf("CalendarToJSON: %+v", got)
	}
}
