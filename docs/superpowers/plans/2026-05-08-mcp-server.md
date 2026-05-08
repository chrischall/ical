# ical MCP Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a new `ical mcp` subcommand that hosts a stdio-based MCP server exposing the full calendar tool surface (15 tools: list/get/search/today/upcoming/calendars/export/create-event/update-event/delete-event/create-calendar/update-calendar/delete-calendar/import) so Claude Desktop and other MCP clients can drive the user's macOS Calendar through the same EventKit-backed engine the CLI uses. Includes a `--print-config` helper that emits a ready-to-paste client config snippet.

**Architecture:** A new `internal/mcp` package wraps the official `github.com/modelcontextprotocol/go-sdk` library. Tool handlers go through a narrow `internal/calclient.Client` interface so they can be tested with an in-memory fake (no EventKit required for CI). Pure helpers (filter and date utilities) move to `internal/calfilter` so both cobra commands and MCP handlers can share them. The `ical mcp` subcommand redirects logging to stderr/file before any other code runs so stdout stays exclusively for the JSON-RPC channel.

**Tech Stack:**
- Go 1.24 + cobra (existing)
- `github.com/modelcontextprotocol/go-sdk` v1.6.0 (new)
- `github.com/BRO3886/go-eventkit` v0.7.0 (existing — `calendar` for I/O, `dateparser` for NL dates)
- Standard library `log/slog` for structured logging

---

## Reference: External APIs Used

These signatures are referenced repeatedly. Pulled from the actual installed modules.

**`github.com/BRO3886/go-eventkit/calendar` (`Client`):**

```go
func New() (*Client, error)                                                  // returns cached singleton
func (c *Client) Calendars() ([]Calendar, error)
func (c *Client) Events(start, end time.Time, opts ...ListOption) ([]Event, error)
func (c *Client) Event(id string) (*Event, error)
func (c *Client) CreateEvent(input CreateEventInput) (*Event, error)
func (c *Client) UpdateEvent(id string, input UpdateEventInput, span Span) (*Event, error)
func (c *Client) DeleteEvent(id string, span Span) error
func (c *Client) DeleteEvents(ids []string, span Span) map[string]error
func (c *Client) CreateCalendar(input CreateCalendarInput) (*Calendar, error)
func (c *Client) UpdateCalendar(id string, input UpdateCalendarInput) (*Calendar, error)
func (c *Client) DeleteCalendar(id string) error
```

`Span` is `calendar.SpanThisEvent` (default for non-recurring) or `calendar.SpanFutureEvents`.

**`github.com/modelcontextprotocol/go-sdk/mcp`:**

```go
func NewServer(impl *Implementation, opts *ServerOptions) *Server
func AddTool[In, Out any](s *Server, t *Tool, h ToolHandlerFor[In, Out])
func NewInMemoryTransports() (Transport, Transport)         // for tests
type StdioTransport struct{}                                  // for production
func (s *Server) Run(ctx context.Context, t Transport) error

type ToolHandlerFor[In, Out any] func(ctx context.Context, req *CallToolRequest, input In) (result *CallToolResult, output Out, err error)
type Implementation struct{ Name, Version, Title string }
type Tool struct{ Name, Description, Title string; ... }
type CallToolResult struct{ Content []Content; IsError bool; StructuredContent any; ... }
```

When the handler returns a non-nil `output`, the SDK serializes it as the structured tool result; clients see typed JSON.

---

## File Structure

**New files:**
- `internal/calfilter/filter.go` — moved filter helpers (`filterExcludedCalendars`, `filterRecurring`, `filterIncludedCalendars`, `attendeeMatches`, `normalizeCalendarName`, `normalizeCalendarNames`, `startOfDay`, `endOfDayIfMidnight`)
- `internal/calfilter/filter_test.go` — moved tests
- `internal/calclient/client.go` — `Client` interface + `New()` returning real go-eventkit-backed impl
- `internal/calclient/fake.go` — in-memory `FakeClient` for tests
- `internal/calclient/fake_test.go` — sanity tests for the fake
- `internal/mcp/server.go` — `Server` struct, `NewServer(opts)`, `Run(ctx)`
- `internal/mcp/convert.go` — `EventJSON`, `CalendarJSON` types + converters (mirror `internal/export/json.go` shape)
- `internal/mcp/args.go` — input arg structs with JSON-schema-friendly tags
- `internal/mcp/dates.go` — `parseRange(from, to string) (time.Time, time.Time, error)` shared by tools
- `internal/mcp/tools_events.go` — read+write event tool handlers
- `internal/mcp/tools_calendars.go` — calendar CRUD + list_calendars
- `internal/mcp/tools_import.go` — import_events handler
- `internal/mcp/server_test.go` — round-trip tests via in-memory transport
- `internal/mcp/recurrence.go` — `parseRecurrenceArgs` (recurrence input → `eventkit.RecurrenceRule`)
- `cmd/ical/commands/mcp.go` — `ical mcp` subcommand with `--read-only`, `--log-file`, `--print-config`
- `website/content/docs/mcp.md` — user-facing docs

**Modified files:**
- `go.mod` / `go.sum` — add MCP SDK dependency
- `cmd/ical/commands/list.go` — remove filter helpers (now in `calfilter`), update imports
- `cmd/ical/commands/list_test.go` — adjust imports if needed (most tests stay in `calfilter_test.go`)
- `cmd/ical/commands/root.go` — already loads `mcp.go` via package-level `init()` ; no edits needed
- `internal/export/json.go` — export the `eventExport` struct as `Event` so MCP can reuse it (alternative: re-implement in mcp/convert.go — see Task 5)
- `README.md` — new "MCP server" section
- `CLAUDE.md` — new architecture rule about stdout reservation

---

## Phase A — Foundation refactor (no behavior change)

### Task 1: Extract pure filter and date helpers into `internal/calfilter`

**Files:**
- Create: `internal/calfilter/filter.go`
- Create: `internal/calfilter/filter_test.go`
- Modify: `cmd/ical/commands/list.go` — delete the moved functions, add import
- Modify: `cmd/ical/commands/list_test.go` — delete tests now covered in calfilter
- Modify: `cmd/ical/commands/show.go`, `cmd/ical/commands/delete.go`, `cmd/ical/commands/export.go`, `cmd/ical/commands/search.go` — replace direct calls with `calfilter.X` (only those that reference moved functions)

- [ ] **Step 1: Create `internal/calfilter/filter.go` with all moved helpers**

```go
// Package calfilter contains pure helpers for filtering and bounding event
// queries. They are used by both cobra commands and the MCP server, so they
// live in their own package to avoid circular imports.
package calfilter

import (
	"strings"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
)

// NormalizeCalendarName trims whitespace and lowercases so calendar-name
// comparisons match regardless of accidental padding or casing.
func NormalizeCalendarName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// NormalizeCalendarNames returns the input names normalized, dropping any
// that are empty after normalization.
func NormalizeCalendarNames(names []string) []string {
	var out []string
	for _, n := range names {
		if norm := NormalizeCalendarName(n); norm != "" {
			out = append(out, norm)
		}
	}
	return out
}

// FilterRecurring returns only the non-recurring events. The input slice is
// returned as-is when nothing needs to be dropped so the common case avoids
// an allocation.
func FilterRecurring(events []calendar.Event) []calendar.Event {
	if len(events) == 0 {
		return events
	}
	hasRecurring := false
	for _, e := range events {
		if e.Recurring {
			hasRecurring = true
			break
		}
	}
	if !hasRecurring {
		return events
	}
	filtered := make([]calendar.Event, 0, len(events))
	for _, e := range events {
		if !e.Recurring {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// FilterExcludedCalendars drops events whose calendar name (normalized)
// matches any excluded name. Empty exclude entries are ignored.
func FilterExcludedCalendars(events []calendar.Event, exclude []string) []calendar.Event {
	if len(exclude) == 0 {
		return events
	}
	excluded := make(map[string]bool, len(exclude))
	for _, c := range exclude {
		if n := NormalizeCalendarName(c); n != "" {
			excluded[n] = true
		}
	}
	if len(excluded) == 0 {
		return events
	}
	filtered := make([]calendar.Event, 0, len(events))
	for _, e := range events {
		if !excluded[NormalizeCalendarName(e.Calendar)] {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// FilterIncludedCalendars keeps only events whose calendar name (normalized)
// matches any include entry. Empty include entries are ignored.
func FilterIncludedCalendars(events []calendar.Event, include []string) []calendar.Event {
	if len(include) == 0 {
		return events
	}
	included := make(map[string]bool, len(include))
	for _, c := range include {
		if n := NormalizeCalendarName(c); n != "" {
			included[n] = true
		}
	}
	if len(included) == 0 {
		return events
	}
	filtered := make([]calendar.Event, 0, len(events))
	for _, e := range events {
		if included[NormalizeCalendarName(e.Calendar)] {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// AttendeeMatches returns true if any attendee name/email or the organizer
// contains the (case-insensitive, whitespace-trimmed) query as a substring.
func AttendeeMatches(e calendar.Event, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	for _, att := range e.Attendees {
		if strings.Contains(strings.ToLower(att.Name), q) {
			return true
		}
		if strings.Contains(strings.ToLower(att.Email), q) {
			return true
		}
	}
	if e.Organizer != "" && strings.Contains(strings.ToLower(e.Organizer), q) {
		return true
	}
	return false
}

// StartOfDay returns t at 00:00:00 in t's location.
func StartOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// EndOfDayIfMidnight bumps a midnight time to 23:59:59 so a `--to "feb 12"`
// includes events on the 12th rather than ending at the start of the 12th.
// Times with explicit hours are returned unchanged.
func EndOfDayIfMidnight(t time.Time) time.Time {
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
	}
	return t
}
```

- [ ] **Step 2: Create `internal/calfilter/filter_test.go` with tests for each helper**

Move the relevant cases from `cmd/ical/commands/list_test.go`. Below is the full file.

```go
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
```

- [ ] **Step 3: Run the new tests to verify they pass**

Run: `go test ./internal/calfilter/...`
Expected: PASS, all 7 tests.

- [ ] **Step 4: Delete moved functions from `cmd/ical/commands/list.go`**

Remove these functions from the file:
- `normalizeCalendarName`
- `normalizeCalendarNames`
- `filterRecurring`
- `filterExcludedCalendars`
- `filterIncludedCalendars`
- `attendeeMatches`
- `startOfDay`
- `endOfDayIfMidnight`

Add the import (alphabetical with existing imports):

```go
import (
	"fmt"
	"sort"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
	"github.com/BRO3886/go-eventkit/dateparser"
	"github.com/BRO3886/ical/internal/calfilter"
	"github.com/BRO3886/ical/internal/ui"
	"github.com/spf13/cobra"
)
```

(`strings` import is no longer needed if no other code in the file uses it — verify and remove if so.)

Update call sites in `listEvents` to use the package-qualified names: `calfilter.FilterExcludedCalendars(events, listExcludeCalendar)`, `calfilter.FilterRecurring(events)`, `calfilter.AttendeeMatches(e, listAttendee)`, `calfilter.NormalizeCalendarNames(listCalendars)` (in `buildListOptions`), `calfilter.StartOfDay(now)` (in `RunE`), `calfilter.EndOfDayIfMidnight(t)` (in `RunE`).

- [ ] **Step 5: Replace remaining call sites in other command files**

Run: `grep -lrn -E "(filterExcludedCalendars|filterRecurring|filterIncludedCalendars|attendeeMatches|normalizeCalendarName|startOfDay|endOfDayIfMidnight)" cmd/ical/commands/`

For each file other than `list.go` returned by that grep, replace bare calls with `calfilter.X` and add the `"github.com/BRO3886/ical/internal/calfilter"` import.

Likely affected files based on existing structure: `delete.go`, `export.go`, `search.go`, `show.go`, `today.go`, `upcoming.go`. Confirm via the grep.

- [ ] **Step 6: Trim moved tests from `cmd/ical/commands/list_test.go`**

Inspect `cmd/ical/commands/list_test.go` and `cmd/ical/commands/attendee_test.go`. Delete tests that are now covered by `internal/calfilter/filter_test.go` (i.e., tests of the pure helpers). Leave tests that exercise behavior specific to the cobra command flow (e.g., `buildListOptions` which still uses package-internal flag globals).

- [ ] **Step 7: Run full test suite and build**

Run: `go test ./...`
Expected: PASS (no behavior change, just relocation).

Run: `go build ./...`
Expected: builds clean.

- [ ] **Step 8: Commit**

```bash
git add internal/calfilter cmd/ical/commands
git commit -m "refactor(calfilter): move pure filter and date helpers into shared package

Carves filter and date utility helpers out of cmd/ical/commands so the
upcoming MCP server package can import them without dragging cobra in.
No behavior change."
```

---

### Task 2: Define `calclient.Client` interface + real implementation

**Files:**
- Create: `internal/calclient/client.go`
- Create: `internal/calclient/fake.go`
- Create: `internal/calclient/fake_test.go`

- [ ] **Step 1: Write the failing fake-implements-interface test**

Create `internal/calclient/fake_test.go`:

```go
package calclient

import "testing"

// Compile-time check: FakeClient must satisfy Client.
var _ Client = (*FakeClient)(nil)

func TestFakeClient_RoundTripEvent(t *testing.T) {
	f := NewFakeClient()
	f.SeedCalendar("Work", "cal-1")
	created, err := f.CreateEvent(makeFakeCreateInput("Standup", "Work"))
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("expected generated ID, got empty")
	}
	got, err := f.Event(created.ID)
	if err != nil {
		t.Fatalf("Event: %v", err)
	}
	if got.Title != "Standup" {
		t.Errorf("Title = %q, want Standup", got.Title)
	}
}
```

(`makeFakeCreateInput` is defined in `fake.go` Step 3.)

- [ ] **Step 2: Run test to verify failure**

Run: `go test ./internal/calclient/...`
Expected: build error — `Client`, `FakeClient`, `NewFakeClient`, `makeFakeCreateInput` undefined.

- [ ] **Step 3: Create `internal/calclient/client.go`**

```go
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
```

- [ ] **Step 4: Create `internal/calclient/fake.go`**

```go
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
```

- [ ] **Step 5: Run the test to verify it passes**

Run: `go test ./internal/calclient/...`
Expected: PASS, both compile-check and `TestFakeClient_RoundTripEvent`.

- [ ] **Step 6: Build and commit**

```bash
go build ./...
git add internal/calclient
git commit -m "feat(calclient): add narrow Client interface with go-eventkit-backed real impl and in-memory fake

Introduces internal/calclient as the test seam for upcoming MCP tool
handlers. The real impl proxies directly to go-eventkit; the fake
runs anywhere (no cgo)."
```

---

## Phase B — MCP server skeleton

### Task 3: Add MCP SDK dependency and an empty server that boots over stdio

**Files:**
- Modify: `go.mod`, `go.sum`
- Create: `internal/mcp/server.go`
- Create: `internal/mcp/server_test.go`

- [ ] **Step 1: Add the MCP SDK dependency**

Run:
```bash
go get github.com/modelcontextprotocol/go-sdk@v1.6.0
```

Expected: `go.mod` adds the require line; `go.sum` updated.

- [ ] **Step 2: Write the failing skeleton test**

Create `internal/mcp/server_test.go`:

```go
package mcp_test

import (
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calclient"
	icalmcp "github.com/BRO3886/ical/internal/mcp"
)

// newTestPair starts the ical MCP server connected to an in-memory test
// client. The returned cleanup func tears both sessions down.
func newTestPair(t *testing.T, opts icalmcp.Options) (*mcpsdk.ClientSession, *calclient.FakeClient, func()) {
	t.Helper()
	cal := calclient.NewFakeClient()
	opts.Client = cal

	server, err := icalmcp.NewServer(opts)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	t1, t2 := mcpsdk.NewInMemoryTransports()
	ctx := context.Background()

	srvSession, err := server.SDK().Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}

	cleanup := func() {
		_ = clientSession.Close()
		_ = srvSession.Wait()
	}
	return clientSession, cal, cleanup
}

func TestServer_ListTools_Empty(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()

	res, err := client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	// Skeleton has no tools yet — assertion will be tightened in later tasks.
	if res == nil {
		t.Fatalf("expected non-nil tools list")
	}
}
```

- [ ] **Step 3: Run the test to verify it fails**

Run: `go test ./internal/mcp/...`
Expected: build error — `internal/mcp` package does not exist.

- [ ] **Step 4: Create `internal/mcp/server.go`**

```go
// Package mcp implements ical's MCP server. It exposes the calendar tool
// surface (read, write, calendar CRUD, import/export) over the Model Context
// Protocol, transported via stdio so MCP-aware clients (Claude Desktop, etc.)
// can drive macOS Calendar through the same engine the CLI uses.
package mcp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calclient"
)

// Options configures a Server.
type Options struct {
	// Client is the calendar client tool handlers call. Required.
	Client calclient.Client
	// Version is the version string surfaced to clients via the MCP
	// `initialize` response. Defaults to "dev".
	Version string
	// ReadOnly suppresses every tool that mutates state.
	ReadOnly bool
	// Logger receives diagnostic logs. Defaults to a stderr JSON handler.
	Logger *slog.Logger
}

// Server wraps an mcpsdk.Server with ical-specific tool registration.
type Server struct {
	sdk    *mcpsdk.Server
	cal    calclient.Client
	log    *slog.Logger
	opts   Options
}

// NewServer constructs a Server with all tools registered. Returns an error
// if Options.Client is nil.
func NewServer(opts Options) (*Server, error) {
	if opts.Client == nil {
		return nil, errors.New("calclient.Client is required")
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	}

	sdk := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "ical",
		Version: opts.Version,
		Title:   "macOS Calendar",
	}, nil)

	s := &Server{sdk: sdk, cal: opts.Client, log: opts.Logger, opts: opts}
	s.registerTools()
	return s, nil
}

// SDK exposes the underlying *mcpsdk.Server for tests that need direct access
// (e.g., Connect with an in-memory transport).
func (s *Server) SDK() *mcpsdk.Server { return s.sdk }

// Run starts the stdio transport and blocks until ctx is canceled or stdin
// closes. The MCP SDK reads from os.Stdin and writes to os.Stdout, so callers
// must redirect any other stdout writes elsewhere before calling Run.
func (s *Server) Run(ctx context.Context) error {
	return s.sdk.Run(ctx, &mcpsdk.StdioTransport{})
}

// registerTools is the single point that wires every tool. It is split per
// category in tools_*.go files. Right now it does nothing; later tasks add
// concrete tool registrations.
func (s *Server) registerTools() {
	// Read tools (always registered).
	s.registerEventReadTools()
	s.registerCalendarReadTools()
	if s.opts.ReadOnly {
		return
	}
	// Write tools.
	s.registerEventWriteTools()
	s.registerCalendarWriteTools()
	s.registerImportTools()
}

// Stub registration funcs — each task in Phase C/D/E adds the bodies.
func (s *Server) registerEventReadTools()     {}
func (s *Server) registerEventWriteTools()    {}
func (s *Server) registerCalendarReadTools()  {}
func (s *Server) registerCalendarWriteTools() {}
func (s *Server) registerImportTools()        {}

// discardLogger is a slog logger that drops everything; used by callers that
// want to suppress MCP server logs entirely.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

var _ = discardLogger // referenced by future tasks
```

- [ ] **Step 5: Run the skeleton test**

Run: `go test ./internal/mcp/...`
Expected: PASS — `TestServer_ListTools_Empty` boots the server, lists tools, gets an empty list.

- [ ] **Step 6: Build the whole module**

Run: `go build ./...`
Expected: builds.

- [ ] **Step 7: Commit**

```bash
git add go.mod go.sum internal/mcp
git commit -m "feat(mcp): add MCP server skeleton with stdio transport

Adds the official modelcontextprotocol/go-sdk dependency and the
internal/mcp package. Server boots over an in-memory transport in tests
and is ready for tool registration in subsequent commits."
```

---

### Task 4: Add convert.go (calendar.Event → MCP JSON shape)

**Files:**
- Create: `internal/mcp/convert.go`
- Create: `internal/mcp/convert_test.go`

- [ ] **Step 1: Write the failing converter test**

Create `internal/mcp/convert_test.go`:

```go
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
		Status:     calendar.EventStatusConfirmed,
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
```

- [ ] **Step 2: Run test to verify failure**

Run: `go test ./internal/mcp/...`
Expected: build error — `EventToJSON`, `EventsToJSON`, `CalendarToJSON`, `EventJSON`, `CalendarJSON` undefined.

- [ ] **Step 3: Create `internal/mcp/convert.go`**

```go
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
		IsReadOnly: c.IsReadOnly,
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
```

- [ ] **Step 4: Verify Calendar struct fields exist**

Run: `grep -nE "^	(ID|Title|Source|Color|Type|IsReadOnly)" /Users/chris/go/pkg/mod/github.com/\!b\!r\!o3886/go-eventkit@v0.7.0/calendar/calendar.go | head -20`

Expected: each referenced field is present. If `IsReadOnly` or `Type` differ, adjust `CalendarToJSON` to match the real shape (likely `IsImmutable` or similar — adapt the field assignment but keep the JSON output keys stable). Use the real field name; don't invent.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/mcp/...`
Expected: all three convert tests PASS plus the skeleton test from Task 3.

- [ ] **Step 6: Commit**

```bash
git add internal/mcp/convert.go internal/mcp/convert_test.go
git commit -m "feat(mcp): add event/calendar JSON shape converters

Mirrors internal/export/json.go field names so MCP tool results round-trip
through the existing import/export code unchanged."
```

---

## Phase C — Read tools

### Task 5: list_events tool

**Files:**
- Create: `internal/mcp/args.go` (input arg structs, additive across tasks)
- Create: `internal/mcp/dates.go` (range parsing helper, additive across tasks)
- Create: `internal/mcp/tools_events.go` (handler, additive across tasks)
- Modify: `internal/mcp/server_test.go` (add list_events round-trip test)

- [ ] **Step 1: Write the failing list_events round-trip test**

Append to `internal/mcp/server_test.go`:

```go
import "encoding/json"

func TestListEventsTool_RoundTrip(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()

	now := time.Now().UTC()
	fake.SeedEvent(calendar.Event{
		ID:        "ev-1",
		Title:     "Standup",
		StartDate: now.Add(-time.Hour),
		EndDate:   now.Add(time.Hour),
		Calendar:  "Work",
	})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "list_events",
		Arguments: map[string]any{
			"from": now.Add(-2 * time.Hour).Format(time.RFC3339),
			"to":   now.Add(2 * time.Hour).Format(time.RFC3339),
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool returned error: %+v", res.Content)
	}

	var got struct {
		Events []icalmcp.EventJSON `json:"events"`
	}
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Events) != 1 || got.Events[0].Title != "Standup" {
		t.Errorf("expected 1 event titled Standup, got %+v", got.Events)
	}
}

// mustText extracts the first text content block from a CallToolResult.
func mustText(t *testing.T, res *mcpsdk.CallToolResult) string {
	t.Helper()
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			return tc.Text
		}
	}
	t.Fatalf("no text content in result: %+v", res.Content)
	return ""
}
```

Add the new imports at the top of the file: `"encoding/json"`, `"time"`, `"github.com/BRO3886/go-eventkit/calendar"`.

- [ ] **Step 2: Run test to verify failure**

Run: `go test ./internal/mcp/...`
Expected: tool call returns error "unknown tool: list_events" or similar.

- [ ] **Step 3: Create `internal/mcp/dates.go`**

```go
package mcp

import (
	"errors"
	"time"

	"github.com/BRO3886/go-eventkit/dateparser"

	"github.com/BRO3886/ical/internal/calfilter"
)

// parseRange resolves the from/to args of an event-listing tool. Empty `from`
// defaults to the start of today; empty `to` defaults to from + 7 days. A
// `to` that parses to midnight is bumped to end-of-day (matching CLI
// semantics in the existing list command).
func parseRange(from, to string) (time.Time, time.Time, error) {
	now := time.Now()
	start := calfilter.StartOfDay(now)
	if from != "" {
		t, err := dateparser.ParseDate(from)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid 'from' date: " + err.Error())
		}
		start = t
	}
	end := start.Add(7 * 24 * time.Hour)
	if to != "" {
		t, err := dateparser.ParseDate(to)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("invalid 'to' date: " + err.Error())
		}
		end = calfilter.EndOfDayIfMidnight(t)
	}
	return start, end, nil
}
```

- [ ] **Step 4: Create `internal/mcp/args.go`**

```go
package mcp

// ListEventsArgs is the input for the list_events tool.
type ListEventsArgs struct {
	From             string   `json:"from,omitempty" jsonschema:"Start date — natural language ('today', 'next monday') or ISO 8601. Defaults to start of today."`
	To               string   `json:"to,omitempty" jsonschema:"End date — same formats. Defaults to 'from' + 7 days. Midnight is bumped to end-of-day."`
	Calendar         []string `json:"calendar,omitempty" jsonschema:"Filter to events from these calendar names (case-insensitive). Repeatable."`
	ExcludeCalendar  []string `json:"exclude_calendar,omitempty" jsonschema:"Drop events from these calendar names."`
	CalendarID       string   `json:"calendar_id,omitempty" jsonschema:"Filter by calendar identifier (alternative to calendar names)."`
	Search           string   `json:"search,omitempty" jsonschema:"Substring match against title, location, notes."`
	Attendee         string   `json:"attendee,omitempty" jsonschema:"Match events whose organizer or any attendee contains this substring."`
	ExcludeRecurring bool     `json:"exclude_recurring,omitempty" jsonschema:"Drop recurring events from the result."`
	AllDay           bool     `json:"all_day,omitempty" jsonschema:"Keep only all-day events."`
	SortBy           string   `json:"sort_by,omitempty" jsonschema:"Sort key: start (default), end, title, calendar."`
	Limit            int      `json:"limit,omitempty" jsonschema:"Maximum number of events to return after sorting. 0 = no limit."`
}

// ListEventsResult is the structured output of list_events.
type ListEventsResult struct {
	Events []EventJSON `json:"events"`
	Count  int         `json:"count"`
}
```

(Subsequent tasks append more arg/result structs to this file.)

- [ ] **Step 5: Create `internal/mcp/tools_events.go` with the handler**

```go
package mcp

import (
	"context"
	"sort"

	"github.com/BRO3886/go-eventkit/calendar"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calfilter"
)

func (s *Server) registerEventReadTools() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name: "list_events",
		Description: "List calendar events in a date range with optional filters. " +
			"Defaults: from=start of today, to=from+7 days. Use exclude_recurring=true to skip recurring events.",
	}, s.handleListEvents)
}

func (s *Server) handleListEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args ListEventsArgs) (*mcpsdk.CallToolResult, ListEventsResult, error) {
	from, to, err := parseRange(args.From, args.To)
	if err != nil {
		return errResult("invalid_args", err.Error())
	}

	opts := buildListOpts(args)
	events, err := s.cal.Events(from, to, opts...)
	if err != nil {
		return errResult("upstream", err.Error())
	}

	if args.AllDay {
		filtered := events[:0:0]
		for _, e := range events {
			if e.AllDay {
				filtered = append(filtered, e)
			}
		}
		events = filtered
	}
	events = calfilter.FilterExcludedCalendars(events, args.ExcludeCalendar)
	if args.ExcludeRecurring {
		events = calfilter.FilterRecurring(events)
	}
	if args.Attendee != "" {
		filtered := events[:0:0]
		for _, e := range events {
			if calfilter.AttendeeMatches(e, args.Attendee) {
				filtered = append(filtered, e)
			}
		}
		events = filtered
	}
	sortEventsBy(events, args.SortBy)
	if args.Limit > 0 && len(events) > args.Limit {
		events = events[:args.Limit]
	}

	out := ListEventsResult{Events: EventsToJSON(events), Count: len(events)}
	return okResult(out)
}

func buildListOpts(args ListEventsArgs) []calendar.ListOption {
	var opts []calendar.ListOption
	names := calfilter.NormalizeCalendarNames(args.Calendar)
	switch {
	case len(names) == 1:
		opts = append(opts, calendar.WithCalendar(names[0]))
	case len(names) > 1:
		opts = append(opts, calendar.WithCalendars(names))
	}
	if args.CalendarID != "" {
		opts = append(opts, calendar.WithCalendarID(args.CalendarID))
	}
	if args.Search != "" {
		opts = append(opts, calendar.WithSearch(args.Search))
	}
	return opts
}

func sortEventsBy(events []calendar.Event, key string) {
	switch key {
	case "end":
		sort.Slice(events, func(i, j int) bool { return events[i].EndDate.Before(events[j].EndDate) })
	case "title":
		sort.Slice(events, func(i, j int) bool { return events[i].Title < events[j].Title })
	case "calendar":
		sort.Slice(events, func(i, j int) bool { return events[i].Calendar < events[j].Calendar })
	default:
		sort.Slice(events, func(i, j int) bool { return events[i].StartDate.Before(events[j].StartDate) })
	}
}
```

- [ ] **Step 6: Add `okResult` and `errResult` helpers in `internal/mcp/server.go`**

Append to `server.go`:

```go
import "encoding/json"

// okResult builds a successful CallToolResult that carries the structured
// output as both StructuredContent and a JSON text block (so clients that
// don't use structured outputs still see the data).
func okResult[Out any](out Out) (*mcpsdk.CallToolResult, Out, error) {
	body, _ := json.MarshalIndent(out, "", "  ")
	return &mcpsdk.CallToolResult{
		Content:           []mcpsdk.Content{&mcpsdk.TextContent{Text: string(body)}},
		StructuredContent: out,
	}, out, nil
}

// errResult builds an error CallToolResult and a zero-valued Out so the
// SDK's typed AddTool signature is satisfied.
func errResult[Out any](code, msg string) (*mcpsdk.CallToolResult, Out, error) {
	body, _ := json.Marshal(map[string]string{"code": code, "message": msg})
	var zero Out
	return &mcpsdk.CallToolResult{
		IsError: true,
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(body)}},
	}, zero, nil
}
```

(Add `"encoding/json"` to the existing import block — don't add a second `import` statement.)

- [ ] **Step 7: Run the round-trip test**

Run: `go test ./internal/mcp/... -run TestListEventsTool`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add list_events tool"
```

---

### Task 6: get_event tool

**Files:**
- Modify: `internal/mcp/args.go` (append GetEventArgs)
- Modify: `internal/mcp/tools_events.go` (append handler + registration)
- Modify: `internal/mcp/server_test.go` (append round-trip test)

- [ ] **Step 1: Write the failing test**

Append to `server_test.go`:

```go
func TestGetEventTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()

	fake.SeedEvent(calendar.Event{ID: "ev-7", Title: "Lunch"})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_event",
		Arguments: map[string]any{"event_id": "ev-7"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct{ Event icalmcp.EventJSON `json:"event"` }
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Event.Title != "Lunch" {
		t.Errorf("Title = %q, want Lunch", got.Event.Title)
	}
}

func TestGetEventTool_NotFound(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, _ := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "get_event",
		Arguments: map[string]any{"event_id": "nope"},
	})
	if !res.IsError {
		t.Fatalf("expected IsError, got success")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestGetEventTool`
Expected: FAIL — "unknown tool: get_event".

- [ ] **Step 3: Append `GetEventArgs` and result to `args.go`**

```go
// GetEventArgs is the input for the get_event tool.
type GetEventArgs struct {
	EventID string `json:"event_id" jsonschema:"Event identifier (full or partial UUID prefix). Required."`
}

// GetEventResult wraps a single event.
type GetEventResult struct {
	Event EventJSON `json:"event"`
}
```

- [ ] **Step 4: Append registration + handler to `tools_events.go`**

```go
func (s *Server) registerGetEvent() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "get_event",
		Description: "Fetch a single event by its identifier. Returns 'not_found' if no match.",
	}, s.handleGetEvent)
}

func (s *Server) handleGetEvent(ctx context.Context, _ *mcpsdk.CallToolRequest, args GetEventArgs) (*mcpsdk.CallToolResult, GetEventResult, error) {
	if args.EventID == "" {
		return errResult[GetEventResult]("invalid_args", "event_id is required")
	}
	ev, err := s.cal.Event(args.EventID)
	if err != nil {
		return errResult[GetEventResult]("not_found", err.Error())
	}
	return okResult(GetEventResult{Event: EventToJSON(*ev)})
}
```

Add `s.registerGetEvent()` to the `registerEventReadTools()` body in the same file.

- [ ] **Step 5: Run the test**

Run: `go test ./internal/mcp/... -run TestGetEventTool`
Expected: PASS for both `TestGetEventTool` and `TestGetEventTool_NotFound`.

- [ ] **Step 6: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add get_event tool"
```

---

### Task 7: search_events, today_events, upcoming_events tools

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_events.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing tests**

Append to `server_test.go`:

```go
func TestSearchEventsTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	now := time.Now().UTC()
	fake.SeedEvent(calendar.Event{ID: "1", Title: "Team standup", StartDate: now, EndDate: now.Add(time.Hour)})
	fake.SeedEvent(calendar.Event{ID: "2", Title: "Coffee", StartDate: now, EndDate: now.Add(time.Hour)})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "search_events",
		Arguments: map[string]any{"query": "stand", "from": now.Format(time.RFC3339), "to": now.Add(2 * time.Hour).Format(time.RFC3339)},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	// Fake's Events() ignores ListOptions, so the search returns all events;
	// asserting only that the tool runs end-to-end. (Search semantics are
	// validated end-to-end against the real client in manual smoke tests.)
}

func TestTodayEventsTool(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "today_events",
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}

func TestUpcomingEventsTool(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "upcoming_events",
		Arguments: map[string]any{"days": 3},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run "TestSearchEventsTool|TestTodayEventsTool|TestUpcomingEventsTool"`
Expected: FAIL — three "unknown tool" errors.

- [ ] **Step 3: Append args and handlers**

In `args.go`:

```go
type SearchEventsArgs struct {
	Query string `json:"query" jsonschema:"Substring to match against title, location, notes. Required."`
	From  string `json:"from,omitempty" jsonschema:"Start of search range. Defaults to start of today."`
	To    string `json:"to,omitempty" jsonschema:"End of search range. Defaults to from + 90 days."`
}

type UpcomingEventsArgs struct {
	Days int `json:"days,omitempty" jsonschema:"Number of days from now to include. Defaults to 7."`
}
```

In `tools_events.go`, append to the file and update the read-tools registration body:

```go
// In registerEventReadTools(), append:
//     s.registerSearchEvents()
//     s.registerTodayEvents()
//     s.registerUpcomingEvents()

func (s *Server) registerSearchEvents() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "search_events",
		Description: "Search events in a date range. Default range: today through 90 days out.",
	}, s.handleSearchEvents)
}

func (s *Server) handleSearchEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args SearchEventsArgs) (*mcpsdk.CallToolResult, ListEventsResult, error) {
	if args.Query == "" {
		return errResult[ListEventsResult]("invalid_args", "query is required")
	}
	if args.To == "" {
		args.To = "in 90 days"
	}
	from, to, err := parseRange(args.From, args.To)
	if err != nil {
		return errResult[ListEventsResult]("invalid_args", err.Error())
	}
	opts := []calendar.ListOption{calendar.WithSearch(args.Query)}
	events, err := s.cal.Events(from, to, opts...)
	if err != nil {
		return errResult[ListEventsResult]("upstream", err.Error())
	}
	return okResult(ListEventsResult{Events: EventsToJSON(events), Count: len(events)})
}

func (s *Server) registerTodayEvents() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "today_events",
		Description: "List events occurring today (00:00 to 23:59 in the local timezone).",
	}, s.handleTodayEvents)
}

func (s *Server) handleTodayEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, ListEventsResult, error) {
	now := time.Now()
	from := calfilter.StartOfDay(now)
	to := from.Add(24*time.Hour - time.Second)
	events, err := s.cal.Events(from, to)
	if err != nil {
		return errResult[ListEventsResult]("upstream", err.Error())
	}
	sortEventsBy(events, "start")
	return okResult(ListEventsResult{Events: EventsToJSON(events), Count: len(events)})
}

func (s *Server) registerUpcomingEvents() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "upcoming_events",
		Description: "List events from now through the next N days (default 7).",
	}, s.handleUpcomingEvents)
}

func (s *Server) handleUpcomingEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args UpcomingEventsArgs) (*mcpsdk.CallToolResult, ListEventsResult, error) {
	days := args.Days
	if days <= 0 {
		days = 7
	}
	now := time.Now()
	from := now
	to := calfilter.EndOfDayIfMidnight(calfilter.StartOfDay(now.AddDate(0, 0, days)))
	events, err := s.cal.Events(from, to)
	if err != nil {
		return errResult[ListEventsResult]("upstream", err.Error())
	}
	sortEventsBy(events, "start")
	return okResult(ListEventsResult{Events: EventsToJSON(events), Count: len(events)})
}
```

Add `"time"` to the imports in `tools_events.go`.

- [ ] **Step 4: Run tests**

Run: `go test ./internal/mcp/...`
Expected: all PASS including the three new tests.

- [ ] **Step 5: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add search_events, today_events, upcoming_events tools"
```

---

### Task 8: list_calendars tool

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_calendars.go` (new file), `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append to `server_test.go`:

```go
func TestListCalendarsTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedCalendar("Work", "cal-1")
	fake.SeedCalendar("Personal", "cal-2")

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "list_calendars"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct {
		Calendars []icalmcp.CalendarJSON `json:"calendars"`
	}
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Calendars) != 2 {
		t.Errorf("expected 2 calendars, got %d", len(got.Calendars))
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestListCalendarsTool`
Expected: FAIL — "unknown tool: list_calendars".

- [ ] **Step 3: Append result type to `args.go`**

```go
type ListCalendarsResult struct {
	Calendars []CalendarJSON `json:"calendars"`
	Count     int            `json:"count"`
}
```

- [ ] **Step 4: Create `internal/mcp/tools_calendars.go`**

```go
package mcp

import (
	"context"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) registerCalendarReadTools() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "list_calendars",
		Description: "List all calendars available to the user, including read-only ones (subscribed, birthdays).",
	}, s.handleListCalendars)
}

func (s *Server) handleListCalendars(ctx context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, ListCalendarsResult, error) {
	cals, err := s.cal.Calendars()
	if err != nil {
		return errResult[ListCalendarsResult]("upstream", err.Error())
	}
	out := ListCalendarsResult{Calendars: CalendarsToJSON(cals), Count: len(cals)}
	return okResult(out)
}
```

- [ ] **Step 5: Run test**

Run: `go test ./internal/mcp/... -run TestListCalendarsTool`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add list_calendars tool"
```

---

### Task 9: export_events tool

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_events.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append to `server_test.go`:

```go
func TestExportEventsTool_JSON(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	now := time.Now().UTC()
	fake.SeedEvent(calendar.Event{ID: "ev-1", Title: "Standup", StartDate: now, EndDate: now.Add(time.Hour)})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "export_events",
		Arguments: map[string]any{
			"format": "json",
			"from":   now.Add(-time.Hour).Format(time.RFC3339),
			"to":     now.Add(time.Hour).Format(time.RFC3339),
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct {
		Format string `json:"format"`
		Data   string `json:"data"`
	}
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Format != "json" || got.Data == "" {
		t.Errorf("unexpected payload: %+v", got)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestExportEventsTool`
Expected: FAIL — "unknown tool: export_events".

- [ ] **Step 3: Append args + result to `args.go`**

```go
type ExportEventsArgs struct {
	Format          string   `json:"format" jsonschema:"Output format: json, csv, or ics. Required."`
	From            string   `json:"from,omitempty" jsonschema:"Start date — see list_events."`
	To              string   `json:"to,omitempty" jsonschema:"End date — see list_events."`
	Calendar        []string `json:"calendar,omitempty"`
	ExcludeCalendar []string `json:"exclude_calendar,omitempty"`
}

type ExportEventsResult struct {
	Format string `json:"format"`
	Count  int    `json:"count"`
	Data   string `json:"data"`
}
```

- [ ] **Step 4: Append handler to `tools_events.go`**

Add `"bytes"` and `"github.com/BRO3886/ical/internal/export"` to imports.

```go
func (s *Server) registerExportEvents() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "export_events",
		Description: "Serialize events in a date range as JSON, CSV, or ICS. Returns the payload as a string in the result.",
	}, s.handleExportEvents)
}

func (s *Server) handleExportEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args ExportEventsArgs) (*mcpsdk.CallToolResult, ExportEventsResult, error) {
	switch args.Format {
	case "json", "csv", "ics":
	default:
		return errResult[ExportEventsResult]("invalid_args", "format must be json, csv, or ics")
	}
	from, to, err := parseRange(args.From, args.To)
	if err != nil {
		return errResult[ExportEventsResult]("invalid_args", err.Error())
	}
	opts := buildListOpts(ListEventsArgs{Calendar: args.Calendar})
	events, err := s.cal.Events(from, to, opts...)
	if err != nil {
		return errResult[ExportEventsResult]("upstream", err.Error())
	}
	events = calfilter.FilterExcludedCalendars(events, args.ExcludeCalendar)

	var buf bytes.Buffer
	switch args.Format {
	case "json":
		err = export.JSON(events, &buf)
	case "csv":
		err = export.CSV(events, &buf)
	case "ics":
		err = export.ICS(events, &buf)
	}
	if err != nil {
		return errResult[ExportEventsResult]("upstream", err.Error())
	}
	return okResult(ExportEventsResult{Format: args.Format, Count: len(events), Data: buf.String()})
}
```

Append `s.registerExportEvents()` to the `registerEventReadTools()` body.

- [ ] **Step 5: Verify the export package method names**

Run: `grep -nE "^func (JSON|CSV|ICS)" internal/export/*.go`
Expected: matches the three function names used. If a name differs (e.g., `WriteJSON`), update the call site.

- [ ] **Step 6: Run tests**

Run: `go test ./internal/mcp/... -run TestExportEventsTool`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add export_events tool"
```

---

## Phase D — Write event tools

### Task 10: create_event tool

**Files:** `internal/mcp/args.go`, `internal/mcp/recurrence.go` (new), `internal/mcp/tools_events.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append to `server_test.go`:

```go
func TestCreateEventTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedCalendar("Work", "cal-1")

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "create_event",
		Arguments: map[string]any{
			"title":    "Standup",
			"start":    "2026-05-08T09:00:00Z",
			"end":      "2026-05-08T09:30:00Z",
			"calendar": "Work",
			"notes":    "Daily sync",
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct{ Event icalmcp.EventJSON `json:"event"` }
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Event.Title != "Standup" || got.Event.ID == "" {
		t.Errorf("unexpected event: %+v", got.Event)
	}
}

func TestCreateEventTool_MissingTitle(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, _ := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "create_event",
		Arguments: map[string]any{"start": "2026-05-08T09:00:00Z", "end": "2026-05-08T09:30:00Z"},
	})
	if !res.IsError {
		t.Errorf("expected IsError when title missing")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestCreateEventTool`
Expected: FAIL — "unknown tool: create_event".

- [ ] **Step 3: Append args + result to `args.go`**

```go
type RecurrenceArgs struct {
	Frequency string   `json:"frequency,omitempty" jsonschema:"daily, weekly, monthly, or yearly."`
	Interval  int      `json:"interval,omitempty" jsonschema:"Recurrence interval (every N units). Default 1."`
	Count     int      `json:"count,omitempty" jsonschema:"Stop after N occurrences (mutually exclusive with until)."`
	Until     string   `json:"until,omitempty" jsonschema:"Stop on this date (natural language or ISO 8601)."`
	ByDay     []string `json:"by_day,omitempty" jsonschema:"Days of week, e.g. ['MO','WE','FR']. Used with weekly frequency."`
}

type CreateEventArgs struct {
	Title       string          `json:"title" jsonschema:"Event title. Required."`
	Start       string          `json:"start" jsonschema:"Start (NL or ISO 8601). Required for non-all-day events."`
	End         string          `json:"end" jsonschema:"End (NL or ISO 8601). Required for non-all-day events."`
	AllDay      bool            `json:"all_day,omitempty" jsonschema:"Mark event as all-day."`
	Calendar    string          `json:"calendar,omitempty" jsonschema:"Calendar name. Defaults to system default."`
	Location    string          `json:"location,omitempty"`
	Notes       string          `json:"notes,omitempty"`
	URL         string          `json:"url,omitempty"`
	Alerts      []string        `json:"alerts,omitempty" jsonschema:"Alert offsets like '15m', '1h', '1d'. Setting any alerts implicitly suppresses calendar defaults."`
	NoAlerts    bool            `json:"no_alerts,omitempty" jsonschema:"Save with zero alerts (suppresses calendar defaults)."`
	TimeZone    string          `json:"timezone,omitempty"`
	Recurrence  *RecurrenceArgs `json:"recurrence,omitempty"`
}

type EventResult struct {
	Event EventJSON `json:"event"`
}
```

- [ ] **Step 4: Create `internal/mcp/recurrence.go`**

```go
package mcp

import (
	"errors"
	"strings"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
	"github.com/BRO3886/go-eventkit/dateparser"
	eventkit "github.com/BRO3886/go-eventkit"
)

func parseRecurrence(args *RecurrenceArgs) ([]eventkit.RecurrenceRule, error) {
	if args == nil || args.Frequency == "" {
		return nil, nil
	}
	rule := eventkit.RecurrenceRule{Interval: 1}
	switch strings.ToLower(args.Frequency) {
	case "daily":
		rule.Frequency = eventkit.FrequencyDaily
	case "weekly":
		rule.Frequency = eventkit.FrequencyWeekly
	case "monthly":
		rule.Frequency = eventkit.FrequencyMonthly
	case "yearly":
		rule.Frequency = eventkit.FrequencyYearly
	default:
		return nil, errors.New("recurrence.frequency must be daily, weekly, monthly, or yearly")
	}
	if args.Interval > 0 {
		rule.Interval = args.Interval
	}
	if args.Count > 0 && args.Until != "" {
		return nil, errors.New("recurrence.count and recurrence.until are mutually exclusive")
	}
	if args.Count > 0 {
		rule.Count = args.Count
	}
	if args.Until != "" {
		t, err := dateparser.ParseDate(args.Until)
		if err != nil {
			return nil, errors.New("invalid recurrence.until: " + err.Error())
		}
		rule.EndDate = &t
	}
	for _, d := range args.ByDay {
		wd, err := parseWeekday(d)
		if err != nil {
			return nil, err
		}
		rule.DaysOfWeek = append(rule.DaysOfWeek, wd)
	}
	if err := rule.Validate(); err != nil {
		return nil, err
	}
	return []eventkit.RecurrenceRule{rule}, nil
}

func parseWeekday(s string) (eventkit.Weekday, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "SU", "SUN", "SUNDAY":
		return eventkit.Sunday, nil
	case "MO", "MON", "MONDAY":
		return eventkit.Monday, nil
	case "TU", "TUE", "TUESDAY":
		return eventkit.Tuesday, nil
	case "WE", "WED", "WEDNESDAY":
		return eventkit.Wednesday, nil
	case "TH", "THU", "THURSDAY":
		return eventkit.Thursday, nil
	case "FR", "FRI", "FRIDAY":
		return eventkit.Friday, nil
	case "SA", "SAT", "SATURDAY":
		return eventkit.Saturday, nil
	}
	return eventkit.Sunday, errors.New("unknown weekday: " + s)
}

// parseAlerts converts ["15m","1h"] strings into calendar.Alert offsets.
// Negative durations are stored (alerts fire before the event start).
func parseAlerts(in []string) ([]calendar.Alert, error) {
	out := make([]calendar.Alert, 0, len(in))
	for _, s := range in {
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil {
			return nil, errors.New("invalid alert offset " + s + ": " + err.Error())
		}
		// negative offset = before-event
		out = append(out, calendar.Alert{Offset: -d})
	}
	return out, nil
}
```

- [ ] **Step 5: Verify go-eventkit recurrence/Weekday/Alert symbols**

Run: `grep -nE "(Frequency|Weekday|Alert|RecurrenceRule|Sunday|Monday)" /Users/chris/go/pkg/mod/github.com/\!b\!r\!o3886/go-eventkit@v0.7.0/recurrence.go /Users/chris/go/pkg/mod/github.com/\!b\!r\!o3886/go-eventkit@v0.7.0/calendar/calendar.go 2>/dev/null | head -40`

Expected: confirms the constants used in `recurrence.go` exist (`eventkit.FrequencyDaily`, etc., `eventkit.Monday`, etc.). If the constants live in a different package or with different names (e.g., `eventkit.RecurrenceFrequencyDaily`), update `recurrence.go` to match. The existing code in `cmd/ical/commands/add.go` already uses these symbols correctly — cross-check there.

- [ ] **Step 6: Append `create_event` handler to `tools_events.go`**

```go
// In a new helper section near the bottom, plus add registration in
// registerEventWriteTools().

func (s *Server) registerEventWriteTools() {
	s.registerCreateEvent()
	s.registerUpdateEvent() // added in Task 11
	s.registerDeleteEvent() // added in Task 12
}

func (s *Server) registerCreateEvent() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "create_event",
		Description: "Create a new calendar event. Title and (start, end) — or all_day=true with start — are required.",
	}, s.handleCreateEvent)
}

func (s *Server) handleCreateEvent(ctx context.Context, _ *mcpsdk.CallToolRequest, args CreateEventArgs) (*mcpsdk.CallToolResult, EventResult, error) {
	if args.Title == "" {
		return errResult[EventResult]("invalid_args", "title is required")
	}
	if args.Start == "" || args.End == "" {
		return errResult[EventResult]("invalid_args", "start and end are required")
	}
	start, err := dateparser.ParseDate(args.Start)
	if err != nil {
		return errResult[EventResult]("invalid_args", "invalid start: "+err.Error())
	}
	end, err := dateparser.ParseDate(args.End)
	if err != nil {
		return errResult[EventResult]("invalid_args", "invalid end: "+err.Error())
	}
	rules, err := parseRecurrence(args.Recurrence)
	if err != nil {
		return errResult[EventResult]("invalid_args", err.Error())
	}
	alerts, err := parseAlerts(args.Alerts)
	if err != nil {
		return errResult[EventResult]("invalid_args", err.Error())
	}
	input := calendar.CreateEventInput{
		Title:                 args.Title,
		StartDate:             start,
		EndDate:               end,
		AllDay:                args.AllDay,
		Calendar:              args.Calendar,
		Location:              args.Location,
		Notes:                 args.Notes,
		URL:                   args.URL,
		TimeZone:              args.TimeZone,
		Alerts:                alerts,
		SuppressDefaultAlarms: args.NoAlerts || len(alerts) > 0,
		RecurrenceRules:       rules,
	}
	ev, err := s.cal.CreateEvent(input)
	if err != nil {
		return errResult[EventResult]("upstream", err.Error())
	}
	return okResult(EventResult{Event: EventToJSON(*ev)})
}
```

Add `"github.com/BRO3886/go-eventkit/dateparser"` to imports.

- [ ] **Step 7: Stub `registerUpdateEvent` and `registerDeleteEvent`**

To keep the file compiling between tasks, add temporary stubs that will be replaced:

```go
func (s *Server) registerUpdateEvent() {}
func (s *Server) registerDeleteEvent() {}
```

These get real bodies in Tasks 11 and 12.

- [ ] **Step 8: Run tests**

Run: `go test ./internal/mcp/... -run TestCreateEventTool`
Expected: PASS for both `TestCreateEventTool` and `TestCreateEventTool_MissingTitle`. Other tests still PASS.

- [ ] **Step 9: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add create_event tool with recurrence and alert support"
```

---

### Task 11: update_event tool

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_events.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append:

```go
func TestUpdateEventTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedEvent(calendar.Event{ID: "ev-1", Title: "Old", StartDate: time.Now(), EndDate: time.Now().Add(time.Hour)})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "update_event",
		Arguments: map[string]any{
			"event_id": "ev-1",
			"title":    "New Title",
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct{ Event icalmcp.EventJSON `json:"event"` }
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Event.Title != "New Title" {
		t.Errorf("Title = %q, want New Title", got.Event.Title)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestUpdateEventTool`
Expected: FAIL.

- [ ] **Step 3: Append args to `args.go`**

```go
type UpdateEventArgs struct {
	EventID  string  `json:"event_id" jsonschema:"Event identifier. Required."`
	Title    *string `json:"title,omitempty"`
	Start    *string `json:"start,omitempty"`
	End      *string `json:"end,omitempty"`
	AllDay   *bool   `json:"all_day,omitempty"`
	Calendar *string `json:"calendar,omitempty" jsonschema:"Move event to this calendar by name."`
	Location *string `json:"location,omitempty"`
	Notes    *string `json:"notes,omitempty"`
	URL      *string `json:"url,omitempty"`
	TimeZone *string `json:"timezone,omitempty"`
	Span     string  `json:"span,omitempty" jsonschema:"For recurring events: 'this' (default) or 'future'."`
}
```

- [ ] **Step 4: Replace `registerUpdateEvent` stub in `tools_events.go`**

```go
func (s *Server) registerUpdateEvent() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "update_event",
		Description: "Update fields on an existing event. Only fields you pass are modified.",
	}, s.handleUpdateEvent)
}

func (s *Server) handleUpdateEvent(ctx context.Context, _ *mcpsdk.CallToolRequest, args UpdateEventArgs) (*mcpsdk.CallToolResult, EventResult, error) {
	if args.EventID == "" {
		return errResult[EventResult]("invalid_args", "event_id is required")
	}
	in := calendar.UpdateEventInput{
		Title:    args.Title,
		AllDay:   args.AllDay,
		Calendar: args.Calendar,
		Location: args.Location,
		Notes:    args.Notes,
		URL:      args.URL,
		TimeZone: args.TimeZone,
	}
	if args.Start != nil {
		t, err := dateparser.ParseDate(*args.Start)
		if err != nil {
			return errResult[EventResult]("invalid_args", "invalid start: "+err.Error())
		}
		in.StartDate = &t
	}
	if args.End != nil {
		t, err := dateparser.ParseDate(*args.End)
		if err != nil {
			return errResult[EventResult]("invalid_args", "invalid end: "+err.Error())
		}
		in.EndDate = &t
	}
	span := calendar.SpanThisEvent
	if args.Span == "future" {
		span = calendar.SpanFutureEvents
	}
	ev, err := s.cal.UpdateEvent(args.EventID, in, span)
	if err != nil {
		return errResult[EventResult]("upstream", err.Error())
	}
	return okResult(EventResult{Event: EventToJSON(*ev)})
}
```

- [ ] **Step 5: Verify Span constant names**

Run: `grep -n "Span" /Users/chris/go/pkg/mod/github.com/\!b\!r\!o3886/go-eventkit@v0.7.0/calendar/calendar.go | head -10`
Expected: confirms `calendar.SpanThisEvent` and `calendar.SpanFutureEvents`. If different (e.g., `SpanFuture`), adapt.

- [ ] **Step 6: Run test**

Run: `go test ./internal/mcp/... -run TestUpdateEventTool`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add update_event tool"
```

---

### Task 12: delete_event tool

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_events.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append:

```go
func TestDeleteEventTool_Single(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedEvent(calendar.Event{ID: "ev-1", Title: "Doomed"})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "delete_event",
		Arguments: map[string]any{"event_id": "ev-1"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}

func TestDeleteEventTool_Batch(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedEvent(calendar.Event{ID: "a"})
	fake.SeedEvent(calendar.Event{ID: "b"})

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      "delete_event",
		Arguments: map[string]any{"event_ids": []string{"a", "b"}},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestDeleteEventTool`
Expected: FAIL.

- [ ] **Step 3: Append args + result to `args.go`**

```go
type DeleteEventArgs struct {
	EventID  string   `json:"event_id,omitempty"`
	EventIDs []string `json:"event_ids,omitempty" jsonschema:"Batch deletion. Mutually exclusive with event_id."`
	Span     string   `json:"span,omitempty" jsonschema:"For recurring: 'this' (default) or 'future'."`
}

type DeleteEventResult struct {
	Deleted []string          `json:"deleted"`
	Failed  map[string]string `json:"failed,omitempty"`
}
```

- [ ] **Step 4: Replace `registerDeleteEvent` stub**

```go
func (s *Server) registerDeleteEvent() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "delete_event",
		Description: "Delete one event (event_id) or several (event_ids). No interactive confirmation — caller must verify intent.",
	}, s.handleDeleteEvent)
}

func (s *Server) handleDeleteEvent(ctx context.Context, _ *mcpsdk.CallToolRequest, args DeleteEventArgs) (*mcpsdk.CallToolResult, DeleteEventResult, error) {
	span := calendar.SpanThisEvent
	if args.Span == "future" {
		span = calendar.SpanFutureEvents
	}
	switch {
	case args.EventID != "" && len(args.EventIDs) > 0:
		return errResult[DeleteEventResult]("invalid_args", "use event_id or event_ids, not both")
	case args.EventID != "":
		if err := s.cal.DeleteEvent(args.EventID, span); err != nil {
			return errResult[DeleteEventResult]("upstream", err.Error())
		}
		return okResult(DeleteEventResult{Deleted: []string{args.EventID}})
	case len(args.EventIDs) > 0:
		results := s.cal.DeleteEvents(args.EventIDs, span)
		out := DeleteEventResult{Failed: map[string]string{}}
		for id, err := range results {
			if err == nil {
				out.Deleted = append(out.Deleted, id)
			} else {
				out.Failed[id] = err.Error()
			}
		}
		if len(out.Failed) == 0 {
			out.Failed = nil
		}
		return okResult(out)
	}
	return errResult[DeleteEventResult]("invalid_args", "event_id or event_ids is required")
}
```

- [ ] **Step 5: Run tests**

Run: `go test ./internal/mcp/... -run TestDeleteEventTool`
Expected: PASS for both.

- [ ] **Step 6: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add delete_event tool with batch support"
```

---

## Phase E — Calendar CRUD + import

### Task 13: create_calendar, update_calendar, delete_calendar tools

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_calendars.go`, `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing tests**

Append to `server_test.go`:

```go
func TestCreateCalendarTool(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "create_calendar",
		Arguments: map[string]any{"name": "Side Project", "source": "iCloud"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}

func TestUpdateCalendarTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedCalendar("Old", "cal-1")
	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "update_calendar",
		Arguments: map[string]any{"calendar_id": "cal-1", "name": "New"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}

func TestDeleteCalendarTool(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedCalendar("Goner", "cal-1")
	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "delete_calendar",
		Arguments: map[string]any{"calendar_id": "cal-1"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run "TestCreateCalendarTool|TestUpdateCalendarTool|TestDeleteCalendarTool"`
Expected: FAIL — three "unknown tool" errors.

- [ ] **Step 3: Append args + result to `args.go`**

```go
type CreateCalendarArgs struct {
	Name   string `json:"name" jsonschema:"Display name. Required."`
	Source string `json:"source,omitempty" jsonschema:"Account source (e.g., 'iCloud'). Required by EventKit; defaults are not always available."`
	Color  string `json:"color,omitempty" jsonschema:"Hex color, e.g. '#FF6961'."`
}

type UpdateCalendarArgs struct {
	CalendarID string  `json:"calendar_id" jsonschema:"Calendar identifier. Required."`
	Name       *string `json:"name,omitempty"`
	Color      *string `json:"color,omitempty"`
}

type DeleteCalendarArgs struct {
	CalendarID string `json:"calendar_id" jsonschema:"Calendar identifier. Required."`
}

type CalendarResult struct {
	Calendar CalendarJSON `json:"calendar"`
}

type DeleteCalendarResult struct {
	Deleted string `json:"deleted"`
}
```

- [ ] **Step 4: Append handlers to `tools_calendars.go`**

```go
func (s *Server) registerCalendarWriteTools() {
	s.registerCreateCalendar()
	s.registerUpdateCalendar()
	s.registerDeleteCalendar()
}

func (s *Server) registerCreateCalendar() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "create_calendar",
		Description: "Create a new calendar. Source ('iCloud', a Google account name, etc.) is required.",
	}, s.handleCreateCalendar)
}

func (s *Server) handleCreateCalendar(ctx context.Context, _ *mcpsdk.CallToolRequest, args CreateCalendarArgs) (*mcpsdk.CallToolResult, CalendarResult, error) {
	if args.Name == "" {
		return errResult[CalendarResult]("invalid_args", "name is required")
	}
	cal, err := s.cal.CreateCalendar(calendar.CreateCalendarInput{
		Title: args.Name, Source: args.Source, Color: args.Color,
	})
	if err != nil {
		return errResult[CalendarResult]("upstream", err.Error())
	}
	return okResult(CalendarResult{Calendar: CalendarToJSON(*cal)})
}

func (s *Server) registerUpdateCalendar() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "update_calendar",
		Description: "Rename or recolor a calendar.",
	}, s.handleUpdateCalendar)
}

func (s *Server) handleUpdateCalendar(ctx context.Context, _ *mcpsdk.CallToolRequest, args UpdateCalendarArgs) (*mcpsdk.CallToolResult, CalendarResult, error) {
	if args.CalendarID == "" {
		return errResult[CalendarResult]("invalid_args", "calendar_id is required")
	}
	cal, err := s.cal.UpdateCalendar(args.CalendarID, calendar.UpdateCalendarInput{
		Title: args.Name, Color: args.Color,
	})
	if err != nil {
		return errResult[CalendarResult]("upstream", err.Error())
	}
	return okResult(CalendarResult{Calendar: CalendarToJSON(*cal)})
}

func (s *Server) registerDeleteCalendar() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "delete_calendar",
		Description: "Delete a calendar. Read-only calendars (subscribed, birthdays) cannot be deleted.",
	}, s.handleDeleteCalendar)
}

func (s *Server) handleDeleteCalendar(ctx context.Context, _ *mcpsdk.CallToolRequest, args DeleteCalendarArgs) (*mcpsdk.CallToolResult, DeleteCalendarResult, error) {
	if args.CalendarID == "" {
		return errResult[DeleteCalendarResult]("invalid_args", "calendar_id is required")
	}
	if err := s.cal.DeleteCalendar(args.CalendarID); err != nil {
		return errResult[DeleteCalendarResult]("upstream", err.Error())
	}
	return okResult(DeleteCalendarResult{Deleted: args.CalendarID})
}
```

Add `"github.com/BRO3886/go-eventkit/calendar"` to the file's imports if it isn't already.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/mcp/... -run "TestCreateCalendarTool|TestUpdateCalendarTool|TestDeleteCalendarTool"`
Expected: all three PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add create/update/delete_calendar tools"
```

---

### Task 14: import_events tool

**Files:** `internal/mcp/args.go`, `internal/mcp/tools_import.go` (new), `internal/mcp/server_test.go`

- [ ] **Step 1: Write failing test**

Append:

```go
func TestImportEventsTool_JSON(t *testing.T) {
	client, fake, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	fake.SeedCalendar("Imported", "cal-1")

	payload := `[{"title":"Imported Event","start_date":"2026-05-08T10:00:00Z","end_date":"2026-05-08T11:00:00Z","calendar":"Imported"}]`

	res, err := client.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name: "import_events",
		Arguments: map[string]any{
			"format": "json",
			"data":   payload,
		},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	var got struct {
		Imported int `json:"imported"`
	}
	if err := json.Unmarshal([]byte(mustText(t, res)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Imported != 1 {
		t.Errorf("Imported = %d, want 1", got.Imported)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/mcp/... -run TestImportEventsTool`
Expected: FAIL.

- [ ] **Step 3: Append args/result to `args.go`**

```go
type ImportEventsArgs struct {
	Format   string `json:"format" jsonschema:"json or csv. Required."`
	Data     string `json:"data" jsonschema:"Inline file contents. Required."`
	Calendar string `json:"calendar,omitempty" jsonschema:"Override the calendar field on every imported event."`
}

type ImportEventsResult struct {
	Imported int      `json:"imported"`
	Errors   []string `json:"errors,omitempty"`
}
```

- [ ] **Step 4: Create `internal/mcp/tools_import.go`**

```go
package mcp

import (
	"context"
	"strings"

	"github.com/BRO3886/go-eventkit/calendar"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/export"
)

func (s *Server) registerImportTools() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "import_events",
		Description: "Bulk-create events from inline JSON or CSV data. Pass the file contents in `data`; nothing is read from the filesystem.",
	}, s.handleImportEvents)
}

func (s *Server) handleImportEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args ImportEventsArgs) (*mcpsdk.CallToolResult, ImportEventsResult, error) {
	if args.Data == "" {
		return errResult[ImportEventsResult]("invalid_args", "data is required")
	}
	r := strings.NewReader(args.Data)
	var inputs []calendar.CreateEventInput
	var err error
	switch args.Format {
	case "json":
		inputs, err = export.ParseJSON(r)
	case "csv":
		inputs, err = export.ParseCSV(r)
	default:
		return errResult[ImportEventsResult]("invalid_args", "format must be json or csv")
	}
	if err != nil {
		return errResult[ImportEventsResult]("invalid_args", err.Error())
	}

	out := ImportEventsResult{}
	for i := range inputs {
		if args.Calendar != "" {
			inputs[i].Calendar = args.Calendar
		}
		if _, cerr := s.cal.CreateEvent(inputs[i]); cerr != nil {
			out.Errors = append(out.Errors, cerr.Error())
			continue
		}
		out.Imported++
	}
	return okResult(out)
}
```

We iterate by index so `inputs[i].Calendar = args.Calendar` actually mutates the slice element rather than a value copy.

- [ ] **Step 5: Verify export package signatures**

Run: `grep -nE "func (Parse|JSON|CSV|ICS)" /Users/chris/git/ical/internal/export/*.go`
Expected: confirms `export.ParseJSON(io.Reader) ([]calendar.CreateEventInput, error)`, `export.ParseCSV(io.Reader) ([]calendar.CreateEventInput, error)`, `export.JSON/CSV/ICS(events, w)`. Adjust the import handler if the real names differ.

- [ ] **Step 6: Run test**

Run: `go test ./internal/mcp/... -run TestImportEventsTool`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/mcp
git commit -m "feat(mcp): add import_events tool"
```

---

## Phase F — Wiring + docs

### Task 15: `ical mcp` cobra subcommand

**Files:** `cmd/ical/commands/mcp.go` (new)

- [ ] **Step 1: Confirm the `mcp` package compiles when imported**

Run: `go build -o /dev/null ./internal/mcp`
Expected: builds clean (no test deps in production code).

- [ ] **Step 2: Create `cmd/ical/commands/mcp.go`**

```go
package commands

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/BRO3886/ical/internal/calclient"
	icalmcp "github.com/BRO3886/ical/internal/mcp"
)

var (
	mcpReadOnly    bool
	mcpLogFile     string
	mcpPrintConfig bool
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run an MCP server over stdio",
	Long: `Start a Model Context Protocol (MCP) server that exposes ical's
calendar tools to MCP-aware clients (Claude Desktop, Claude Code, Codex, etc.)
over stdio. The server runs until stdin closes or the parent process exits.

Use --print-config to emit a JSON snippet ready to paste into a client config.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if mcpPrintConfig {
			return printMCPConfig(cmd.OutOrStdout())
		}
		return runMCP(cmd.Context())
	},
	// We intentionally do NOT inherit the root cmd's PersistentPreRun update
	// check — `mcp` always skips it via the existing shouldCheckForUpdate guard
	// (see root.go). No special handling needed here.
}

func init() {
	mcpCmd.Flags().BoolVar(&mcpReadOnly, "read-only", false, "Disable tools that mutate state")
	mcpCmd.Flags().StringVar(&mcpLogFile, "log-file", "", "Append diagnostic logs to this path (default: stderr)")
	mcpCmd.Flags().BoolVar(&mcpPrintConfig, "print-config", false, "Print client config JSON snippet and exit")
	rootCmd.AddCommand(mcpCmd)
}

func runMCP(ctx context.Context) error {
	logger, closer, err := openMCPLogger(mcpLogFile)
	if err != nil {
		return err
	}
	if closer != nil {
		defer closer.Close()
	}

	cal, err := calclient.New()
	if err != nil {
		return fmt.Errorf("calendar access: %w", err)
	}

	server, err := icalmcp.NewServer(icalmcp.Options{
		Client:   cal,
		Version:  versionStr,
		ReadOnly: mcpReadOnly,
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("ical mcp server starting", "version", versionStr, "read_only", mcpReadOnly)
	if err := server.Run(ctx); err != nil {
		// io.EOF / closed stdin is a clean exit.
		if err == io.EOF {
			return nil
		}
		return err
	}
	return nil
}

func openMCPLogger(path string) (*slog.Logger, io.Closer, error) {
	if path == "" {
		return slog.New(slog.NewJSONHandler(os.Stderr, nil)), nil, nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	return slog.New(slog.NewJSONHandler(f, nil)), f, nil
}
```

- [ ] **Step 3: Update `shouldCheckForUpdate` to skip `mcp`**

Edit `cmd/ical/commands/root.go`. Find the block:

```go
name := cmd.Name()
if name == "version" || name == "completion" || name == "skills" {
    return false
}
```

Change to:

```go
name := cmd.Name()
if name == "version" || name == "completion" || name == "skills" || name == "mcp" {
    return false
}
```

- [ ] **Step 4: Verify `versionStr` symbol**

Run: `grep -n versionStr /Users/chris/git/ical/cmd/ical/commands/*.go | head -5`
Expected: `versionStr` is the package-level variable set by `SetVersionInfo`. If the actual symbol differs, update the call in `runMCP`.

- [ ] **Step 5: Build and run a smoke test**

Run: `go build -o bin/ical ./cmd/ical && echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' | ./bin/ical mcp`

Expected: a single line of JSON-RPC response on stdout starting with `{"jsonrpc":"2.0","id":1,"result":...`. The process exits when stdin closes.

If the binary errors with "calendar access" on macOS, the EventKit permission dialog will appear — grant access and re-run. On Linux, expect a clean error message about EventKit being unavailable.

- [ ] **Step 6: Commit**

```bash
git add cmd/ical/commands
git commit -m "feat(mcp): add ical mcp subcommand wiring"
```

---

### Task 16: `--print-config` flag emits client JSON

**Files:** `cmd/ical/commands/mcp.go` (already exists from Task 15)

- [ ] **Step 1: Write a failing test in a new file**

Create `cmd/ical/commands/mcp_test.go`:

```go
package commands

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPrintMCPConfig_ContainsExecutablePathAndArgs(t *testing.T) {
	var buf bytes.Buffer
	if err := printMCPConfig(&buf); err != nil {
		t.Fatalf("printMCPConfig: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n--- output ---\n%s", err, buf.String())
	}

	servers, ok := got["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("missing mcpServers map: %v", got)
	}
	ical, ok := servers["ical"].(map[string]any)
	if !ok {
		t.Fatalf("missing ical entry: %v", servers)
	}
	if _, ok := ical["command"].(string); !ok {
		t.Errorf("missing command string: %v", ical)
	}
	args, ok := ical["args"].([]any)
	if !ok || len(args) != 1 || args[0] != "mcp" {
		t.Errorf("expected args=[\"mcp\"], got %v", ical["args"])
	}
	if !strings.Contains(buf.String(), "\n") {
		t.Errorf("expected pretty-printed JSON with newlines")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./cmd/ical/commands/ -run TestPrintMCPConfig`
Expected: build error — `printMCPConfig` undefined.

- [ ] **Step 3: Add `printMCPConfig` to `cmd/ical/commands/mcp.go`**

Append to the file:

```go
import "encoding/json" // add to existing import block

func printMCPConfig(w io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve binary path: %w", err)
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"ical": map[string]any{
				"command": exe,
				"args":    []string{"mcp"},
			},
		},
	}
	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(body))
	return err
}
```

- [ ] **Step 4: Run test**

Run: `go test ./cmd/ical/commands/ -run TestPrintMCPConfig`
Expected: PASS.

- [ ] **Step 5: Smoke test the binary**

Run: `go build -o bin/ical ./cmd/ical && ./bin/ical mcp --print-config`

Expected output (paths will vary):

```
{
  "mcpServers": {
    "ical": {
      "args": [
        "mcp"
      ],
      "command": "/path/to/bin/ical"
    }
  }
}
```

The command exits 0 immediately without starting a server.

- [ ] **Step 6: Commit**

```bash
git add cmd/ical/commands
git commit -m "feat(mcp): add --print-config flag emitting client JSON snippet"
```

---

### Task 17: --read-only suppresses write tools (verification)

**Files:** `internal/mcp/server_test.go`

- [ ] **Step 1: Write a test that asserts read-only tool list**

Append:

```go
func TestServer_ReadOnly_NoWriteTools(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{ReadOnly: true})
	defer cleanup()

	res, err := client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	writeTools := map[string]bool{
		"create_event":     true,
		"update_event":     true,
		"delete_event":     true,
		"create_calendar":  true,
		"update_calendar":  true,
		"delete_calendar":  true,
		"import_events":    true,
	}
	for _, tool := range res.Tools {
		if writeTools[tool.Name] {
			t.Errorf("ReadOnly server unexpectedly exposed write tool %q", tool.Name)
		}
	}
}

func TestServer_Default_ExposesAllTools(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()
	res, err := client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	want := map[string]bool{
		"list_events": false, "get_event": false, "search_events": false,
		"today_events": false, "upcoming_events": false, "list_calendars": false,
		"export_events": false, "create_event": false, "update_event": false,
		"delete_event": false, "create_calendar": false, "update_calendar": false,
		"delete_calendar": false, "import_events": false,
	}
	for _, tool := range res.Tools {
		if _, ok := want[tool.Name]; ok {
			want[tool.Name] = true
		}
	}
	for name, present := range want {
		if !present {
			t.Errorf("missing tool %q in default server", name)
		}
	}
}
```

- [ ] **Step 2: Run tests**

Run: `go test ./internal/mcp/... -run "TestServer_ReadOnly_NoWriteTools|TestServer_Default_ExposesAllTools"`
Expected: both PASS. If they don't, check that `Server.registerTools` correctly skips the write registrations under `ReadOnly` (it should — implemented in Task 3 and validated now).

- [ ] **Step 3: Tighten the original `TestServer_ListTools_Empty`**

Edit `internal/mcp/server_test.go`. The original test from Task 3 was named `_Empty` and asserted nothing meaningful. Rename and reuse the assertion in `TestServer_Default_ExposesAllTools` — delete `TestServer_ListTools_Empty` since the broader default-tools test now covers tool registration end-to-end.

- [ ] **Step 4: Run the full mcp test suite**

Run: `go test ./internal/mcp/...`
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/mcp
git commit -m "test(mcp): verify read-only mode suppresses write tools"
```

---

### Task 18: Documentation

**Files:** `README.md`, `CLAUDE.md`, `website/content/docs/mcp.md` (new)

- [ ] **Step 1: Add MCP section to `README.md`**

Locate the existing section that lists features (just after the install instructions). Insert a new H2 section. Below is the full block to add:

```markdown
## MCP server

ical can host a Model Context Protocol server so MCP-aware clients (Claude Desktop, Claude Code, Codex, etc.) can read and write your macOS Calendar through the same EventKit-backed engine the CLI uses.

```bash
ical mcp                  # start stdio server
ical mcp --read-only      # only register read tools
ical mcp --print-config   # emit JSON ready for client config files
```

Wire it into Claude Desktop:

```bash
ical mcp --print-config | pbcopy
# paste into ~/Library/Application Support/Claude/claude_desktop_config.json
```

Tools exposed: `list_events`, `get_event`, `search_events`, `today_events`, `upcoming_events`, `list_calendars`, `export_events`, `create_event`, `update_event`, `delete_event`, `create_calendar`, `update_calendar`, `delete_calendar`, `import_events`.
```

- [ ] **Step 2: Add architecture rule to `CLAUDE.md`**

Find the `## Critical: Architecture Rules` section. Append two bullets at the end of the list:

```markdown
- `ical mcp` is a separate command surface that hosts an MCP server over stdio. Tool handlers live in `internal/mcp/` and **must** call `internal/calclient.Client`, never `calendar.New()` directly — that's the test seam. Pure helpers (filters, date utilities) shared between CLI and MCP live in `internal/calfilter/`.
- In `ical mcp`, **stdout is reserved for JSON-RPC**. No `fmt.Println`, no panics that escape, no library logging to stdout. Logs go to stderr or `--log-file`. The only path that writes to stdout from `ical mcp` is `--print-config`, which exits before the server starts.
```

- [ ] **Step 3: Create `website/content/docs/mcp.md`**

```markdown
---
title: "MCP Server"
weight: 60
---

`ical mcp` runs an MCP (Model Context Protocol) server over stdio so MCP-aware clients can drive macOS Calendar through ical.

## Quick start

```bash
ical mcp --print-config | pbcopy
```

Paste the snippet into `~/Library/Application Support/Claude/claude_desktop_config.json` (Claude Desktop), or the equivalent file for your client.

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--read-only` | off | Only register read tools (no create/update/delete/import). |
| `--log-file <path>` | stderr | Append structured JSON logs to a file. |
| `--print-config` | off | Print a JSON config snippet and exit without starting the server. |

## Tools

### Read

- **`list_events`** — events in a date range, with calendar/search/attendee filters.
- **`get_event`** — single event by ID.
- **`search_events`** — substring match in title/location/notes.
- **`today_events`**, **`upcoming_events`** — convenience shortcuts.
- **`list_calendars`** — every calendar including read-only ones.
- **`export_events`** — JSON/CSV/ICS payload returned as a string.

### Write

- **`create_event`** — full event creation including recurrence and alerts.
- **`update_event`** — partial updates; only fields you pass change.
- **`delete_event`** — single ID or batch via `event_ids`.
- **`create_calendar`**, **`update_calendar`**, **`delete_calendar`** — calendar CRUD.
- **`import_events`** — bulk-create from inline JSON or CSV (no filesystem access).

All write tools are suppressed when the server is started with `--read-only`.

## Permissions

The first time the server runs, macOS will prompt for Calendar access on behalf of the *parent process* (e.g., Claude Desktop). If the dialog doesn't appear or is denied, open **System Settings → Privacy & Security → Calendars** and enable the parent app.
```

- [ ] **Step 4: Verify the website builds locally if Hugo is available**

Run: `command -v hugo >/dev/null && (cd website && hugo --quiet) || echo "skip — hugo not installed"`

Expected: builds clean, or "skip" if Hugo isn't installed.

- [ ] **Step 5: Run the full project test suite + build**

Run: `go test ./... && go build ./...`
Expected: all PASS, clean build.

- [ ] **Step 6: Commit**

```bash
git add README.md CLAUDE.md website/content/docs/mcp.md
git commit -m "docs(mcp): document ical mcp subcommand, --print-config, and tool surface"
```

---

## Final verification

- [ ] **Step 1: Run the full test suite once more**

Run: `go test ./... -race`
Expected: PASS, no race conditions.

- [ ] **Step 2: Build a release binary and verify both modes work**

Run:
```bash
go build -o bin/ical ./cmd/ical
./bin/ical mcp --print-config
./bin/ical list --output json | head -1   # confirm CLI still works
```

Expected: print-config emits valid JSON; CLI list still outputs JSON without log noise.

- [ ] **Step 3: Manual smoke test against Claude Desktop**

1. `./bin/ical mcp --print-config | pbcopy`
2. Paste into `~/Library/Application Support/Claude/claude_desktop_config.json`
3. Restart Claude Desktop
4. Ask the model: "list my calendars" — should call `list_calendars`
5. Ask: "what's on my calendar today?" — should call `today_events`
6. Ask: "create a test event tomorrow at 3pm called Plan Demo" — should call `create_event`. Verify the event appears in `Calendar.app`.
7. Delete the test event via the assistant.

Expected: each tool works end-to-end. Document any failures and fix in a follow-up task before declaring complete.

- [ ] **Step 4: Final commit pointing at smoke-test outcome**

If everything passes:
```bash
git tag mcp-server-v1-rc
```

If something fails, capture the failure in a new task in this plan and resume.

---

## Self-review notes (filled in by author)

- **Spec coverage:** every spec section maps to a task. Tools (15) → Tasks 5–14. Invocation/`--print-config` → Tasks 15–16. Read-only → Task 17 (verification; the gating itself happens in Task 3's skeleton). Logging → Task 15 (`openMCPLogger`). Calclient interface extraction + filter helper move → Tasks 1–2. Documentation → Task 18.
- **Method-name consistency:** `Client` interface in Task 2 matches go-eventkit's actual signatures (verified against installed module). `okResult`/`errResult` helpers are defined once in Task 5 Step 6 and reused in every later task.
- **Type consistency:** `EventJSON`, `CalendarJSON`, `ListEventsResult`, `EventResult`, `DeleteEventResult`, `CalendarResult`, `ImportEventsResult`, `ExportEventsResult` are all defined exactly once and referenced by name in subsequent tasks.
- **Steps that say "verify against real module":** Tasks 4 Step 4 (Calendar fields), 10 Step 5 (recurrence/Weekday/Alert symbols), 11 Step 5 (Span constants), 14 Step 5 (export package signatures), and 15 Step 4 (`versionStr`). Each gives the engineer a concrete grep command and tells them what to look for, so a name drift is caught and adjusted at the earliest possible point — not at the end.
