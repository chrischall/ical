package calclient

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

// FakeClient is an in-memory Client used in tests. It is goroutine-safe.
//
// Semantics are intentionally simplified:
//   - Calendars are matched by exact name or ID (no normalization).
//   - Events are stored in insertion order; Events() filters by date overlap
//     and the listOption flags it can see.
//   - DeleteEvents stops on first failure.
type FakeClient struct {
	mu        sync.Mutex
	calendars []calendar.Calendar
	events    []calendar.Event
	nextID    int

	// FailNext optionally causes the next call to any method to return this
	// error. Set by tests that need to exercise upstream-failure paths.
	FailNext error
}

// NewFakeClient returns an empty FakeClient.
func NewFakeClient() *FakeClient {
	return &FakeClient{}
}

// SeedCalendar adds a calendar with the given name and ID.
func (f *FakeClient) SeedCalendar(name, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calendars = append(f.calendars, calendar.Calendar{Title: name, ID: id, Source: "iCloud"})
}

// SeedEvent appends an event to the fake's store.
func (f *FakeClient) SeedEvent(e calendar.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if e.ID == "" {
		f.nextID++
		e.ID = fmt.Sprintf("fake-%d", f.nextID)
	}
	f.events = append(f.events, e)
}

func (f *FakeClient) takeFailure() error {
	if f.FailNext != nil {
		err := f.FailNext
		f.FailNext = nil
		return err
	}
	return nil
}

func (f *FakeClient) Calendars() ([]calendar.Calendar, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	out := make([]calendar.Calendar, len(f.calendars))
	copy(out, f.calendars)
	return out, nil
}

func (f *FakeClient) Events(start, end time.Time, _ ...calendar.ListOption) ([]calendar.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	var out []calendar.Event
	for _, e := range f.events {
		if e.EndDate.Before(start) || e.StartDate.After(end) {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func (f *FakeClient) Event(id string) (*calendar.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	for i := range f.events {
		if f.events[i].ID == id || strings.HasPrefix(f.events[i].ID, id+":") {
			ev := f.events[i]
			return &ev, nil
		}
	}
	return nil, errors.New("event not found")
}

func (f *FakeClient) CreateEvent(input calendar.CreateEventInput) (*calendar.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	if input.Title == "" {
		return nil, errors.New("title required")
	}
	f.nextID++
	ev := calendar.Event{
		ID:        fmt.Sprintf("fake-%d", f.nextID),
		Title:     input.Title,
		StartDate: input.StartDate,
		EndDate:   input.EndDate,
		AllDay:    input.AllDay,
		Calendar:  input.Calendar,
		Location:  input.Location,
		Notes:     input.Notes,
		URL:       input.URL,
		TimeZone:  input.TimeZone,
	}
	f.events = append(f.events, ev)
	return &ev, nil
}

func (f *FakeClient) UpdateEvent(id string, input calendar.UpdateEventInput, _ calendar.Span) (*calendar.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	for i := range f.events {
		if f.events[i].ID != id {
			continue
		}
		if input.Title != nil {
			f.events[i].Title = *input.Title
		}
		if input.StartDate != nil {
			f.events[i].StartDate = *input.StartDate
		}
		if input.EndDate != nil {
			f.events[i].EndDate = *input.EndDate
		}
		if input.Location != nil {
			f.events[i].Location = *input.Location
		}
		if input.Notes != nil {
			f.events[i].Notes = *input.Notes
		}
		if input.URL != nil {
			f.events[i].URL = *input.URL
		}
		if input.Calendar != nil {
			f.events[i].Calendar = *input.Calendar
		}
		if input.AllDay != nil {
			f.events[i].AllDay = *input.AllDay
		}
		if input.TimeZone != nil {
			f.events[i].TimeZone = *input.TimeZone
		}
		ev := f.events[i]
		return &ev, nil
	}
	return nil, errors.New("event not found")
}

func (f *FakeClient) DeleteEvent(id string, _ calendar.Span) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return err
	}
	for i := range f.events {
		if f.events[i].ID == id {
			f.events = append(f.events[:i], f.events[i+1:]...)
			return nil
		}
	}
	return errors.New("event not found")
}

func (f *FakeClient) DeleteEvents(ids []string, span calendar.Span) map[string]error {
	out := make(map[string]error, len(ids))
	for _, id := range ids {
		out[id] = f.DeleteEvent(id, span)
	}
	return out
}

func (f *FakeClient) CreateCalendar(input calendar.CreateCalendarInput) (*calendar.Calendar, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	if input.Title == "" {
		return nil, errors.New("title required")
	}
	f.nextID++
	cal := calendar.Calendar{ID: fmt.Sprintf("cal-%d", f.nextID), Title: input.Title, Source: input.Source, Color: input.Color}
	f.calendars = append(f.calendars, cal)
	return &cal, nil
}

func (f *FakeClient) UpdateCalendar(id string, input calendar.UpdateCalendarInput) (*calendar.Calendar, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return nil, err
	}
	for i := range f.calendars {
		if f.calendars[i].ID != id {
			continue
		}
		if input.Title != nil {
			f.calendars[i].Title = *input.Title
		}
		if input.Color != nil {
			f.calendars[i].Color = *input.Color
		}
		cal := f.calendars[i]
		return &cal, nil
	}
	return nil, errors.New("calendar not found")
}

func (f *FakeClient) DeleteCalendar(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.takeFailure(); err != nil {
		return err
	}
	for i := range f.calendars {
		if f.calendars[i].ID == id {
			f.calendars = append(f.calendars[:i], f.calendars[i+1:]...)
			return nil
		}
	}
	return errors.New("calendar not found")
}

// makeFakeCreateInput is a small helper exposed to tests inside the package.
func makeFakeCreateInput(title, cal string) calendar.CreateEventInput {
	now := time.Now().UTC()
	return calendar.CreateEventInput{
		Title:     title,
		StartDate: now,
		EndDate:   now.Add(time.Hour),
		Calendar:  cal,
	}
}
