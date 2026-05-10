package mcp_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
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
	if got := len(res.Tools); got != 14 {
		t.Errorf("expected 14 tools registered, got %d", got)
	}
}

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

	// StructuredContent arrives as json.RawMessage when produced in-process
	// (e.g. direct handler call) but as map[string]any after JSON round-trip
	// over the in-memory net.Pipe transport. Re-marshal to get a stable []byte
	// regardless of which shape we got.
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Events []icalmcp.EventJSON `json:"events"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Events) != 1 || got.Events[0].Title != "Standup" {
		t.Errorf("expected 1 event titled Standup, got %+v", got.Events)
	}
}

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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Event icalmcp.EventJSON `json:"event"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Format string `json:"format"`
		Data   string `json:"data"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Format != "json" || got.Data == "" {
		t.Errorf("unexpected payload: %+v", got)
	}
}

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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Event icalmcp.EventJSON `json:"event"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Calendars []icalmcp.CalendarJSON `json:"calendars"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Calendars) != 2 {
		t.Errorf("expected 2 calendars, got %d", len(got.Calendars))
	}
}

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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Event icalmcp.EventJSON `json:"event"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Event.Title != "New Title" {
		t.Errorf("Title = %q, want New Title", got.Event.Title)
	}
}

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
	scBytes, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var got struct {
		Imported int `json:"imported"`
	}
	if err := json.Unmarshal(scBytes, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Imported != 1 {
		t.Errorf("Imported = %d, want 1", got.Imported)
	}
}
