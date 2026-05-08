package mcp

import (
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

// EventJSON is the on-the-wire representation of an event for MCP tool
// results. Field names mirror internal/export/json.go so a consumer can
// pipe export → MCP → import without translation.
type EventJSON struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	StartDate  time.Time `json:"start_date"`
	EndDate    time.Time `json:"end_date"`
	AllDay     bool      `json:"all_day"`
	Calendar   string    `json:"calendar"`
	CalendarID string    `json:"calendar_id"`
	Location   string    `json:"location,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	URL        string    `json:"url,omitempty"`
	Status     string    `json:"status"`
	Recurring  bool      `json:"recurring"`
	TimeZone   string    `json:"timezone,omitempty"`
	Organizer  string    `json:"organizer,omitempty"`
	Attendees  []string  `json:"attendees,omitempty"`
}

// CalendarJSON is the on-the-wire representation of a calendar.
type CalendarJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Color      string `json:"color,omitempty"`
	Type       string `json:"type,omitempty"`
	IsReadOnly bool   `json:"is_read_only"`
}

// EventToJSON converts a single event.
func EventToJSON(e calendar.Event) EventJSON {
	out := EventJSON{
		ID:         e.ID,
		Title:      e.Title,
		StartDate:  e.StartDate,
		EndDate:    e.EndDate,
		AllDay:     e.AllDay,
		Calendar:   e.Calendar,
		CalendarID: e.CalendarID,
		Location:   e.Location,
		Notes:      e.Notes,
		URL:        e.URL,
		Status:     e.Status.String(),
		Recurring:  e.Recurring,
		TimeZone:   e.TimeZone,
		Organizer:  e.Organizer,
	}
	for _, att := range e.Attendees {
		display := att.Name
		if display == "" {
			display = att.Email
		}
		if display != "" {
			out.Attendees = append(out.Attendees, display)
		}
	}
	return out
}

// EventsToJSON converts a slice. Returns a non-nil empty slice when the input
// is empty so JSON encoding produces `[]` not `null`.
func EventsToJSON(events []calendar.Event) []EventJSON {
	out := make([]EventJSON, 0, len(events))
	for _, e := range events {
		out = append(out, EventToJSON(e))
	}
	return out
}

// CalendarToJSON converts a single calendar.
func CalendarToJSON(c calendar.Calendar) CalendarJSON {
	return CalendarJSON{
		ID:         c.ID,
		Name:       c.Title,
		Source:     c.Source,
		Color:      c.Color,
		Type:       c.Type.String(),
		IsReadOnly: c.ReadOnly,
	}
}

// CalendarsToJSON converts a slice.
func CalendarsToJSON(cals []calendar.Calendar) []CalendarJSON {
	out := make([]CalendarJSON, 0, len(cals))
	for _, c := range cals {
		out = append(out, CalendarToJSON(c))
	}
	return out
}
