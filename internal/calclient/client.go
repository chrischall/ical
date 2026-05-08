// Package calclient is a narrow interface over go-eventkit's calendar.Client.
// It exists so callers (CLI, MCP server) can be unit-tested with an in-memory
// fake — go-eventkit itself uses cgo and only runs on darwin.
package calclient

import (
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

// Client is the subset of go-eventkit's calendar API the rest of ical uses.
// All methods proxy directly to go-eventkit; no extra logic.
type Client interface {
	Calendars() ([]calendar.Calendar, error)
	Events(start, end time.Time, opts ...calendar.ListOption) ([]calendar.Event, error)
	Event(id string) (*calendar.Event, error)
	CreateEvent(input calendar.CreateEventInput) (*calendar.Event, error)
	UpdateEvent(id string, input calendar.UpdateEventInput, span calendar.Span) (*calendar.Event, error)
	DeleteEvent(id string, span calendar.Span) error
	DeleteEvents(ids []string, span calendar.Span) map[string]error
	CreateCalendar(input calendar.CreateCalendarInput) (*calendar.Calendar, error)
	UpdateCalendar(id string, input calendar.UpdateCalendarInput) (*calendar.Calendar, error)
	DeleteCalendar(id string) error
}

// New returns a Client backed by go-eventkit. On non-darwin platforms,
// go-eventkit's stub implementation is used (every method returns an error).
func New() (Client, error) {
	c, err := calendar.New()
	if err != nil {
		return nil, err
	}
	return realClient{c: c}, nil
}

type realClient struct {
	c *calendar.Client
}

func (r realClient) Calendars() ([]calendar.Calendar, error) { return r.c.Calendars() }

func (r realClient) Events(start, end time.Time, opts ...calendar.ListOption) ([]calendar.Event, error) {
	return r.c.Events(start, end, opts...)
}

func (r realClient) Event(id string) (*calendar.Event, error) { return r.c.Event(id) }

func (r realClient) CreateEvent(input calendar.CreateEventInput) (*calendar.Event, error) {
	return r.c.CreateEvent(input)
}

func (r realClient) UpdateEvent(id string, input calendar.UpdateEventInput, span calendar.Span) (*calendar.Event, error) {
	return r.c.UpdateEvent(id, input, span)
}

func (r realClient) DeleteEvent(id string, span calendar.Span) error {
	return r.c.DeleteEvent(id, span)
}

func (r realClient) DeleteEvents(ids []string, span calendar.Span) map[string]error {
	return r.c.DeleteEvents(ids, span)
}

func (r realClient) CreateCalendar(input calendar.CreateCalendarInput) (*calendar.Calendar, error) {
	return r.c.CreateCalendar(input)
}

func (r realClient) UpdateCalendar(id string, input calendar.UpdateCalendarInput) (*calendar.Calendar, error) {
	return r.c.UpdateCalendar(id, input)
}

func (r realClient) DeleteCalendar(id string) error { return r.c.DeleteCalendar(id) }
