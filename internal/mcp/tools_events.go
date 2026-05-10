package mcp

import (
	"bytes"
	"context"
	"sort"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
	"github.com/BRO3886/go-eventkit/dateparser"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calfilter"
	"github.com/BRO3886/ical/internal/export"
)

func (s *Server) registerEventReadTools() {
	s.registerListEvents()
	s.registerGetEvent()
	s.registerSearchEvents()
	s.registerTodayEvents()
	s.registerUpcomingEvents()
	s.registerExportEvents()
}

func (s *Server) registerListEvents() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name: "list_events",
		Description: "List calendar events in a date range with optional filters. " +
			"Defaults: from=start of today, to=from+7 days. Use exclude_recurring=true to skip recurring events.",
	}, s.handleListEvents)
}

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

func (s *Server) handleListEvents(ctx context.Context, _ *mcpsdk.CallToolRequest, args ListEventsArgs) (*mcpsdk.CallToolResult, ListEventsResult, error) {
	from, to, err := parseRange(args.From, args.To)
	if err != nil {
		return errResult[ListEventsResult]("invalid_args", err.Error())
	}

	opts := buildListOpts(args)
	events, err := s.cal.Events(from, to, opts...)
	if err != nil {
		return errResult[ListEventsResult]("upstream", err.Error())
	}

	if args.AllDay {
		filtered := make([]calendar.Event, 0, len(events))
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
		filtered := make([]calendar.Event, 0, len(events))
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
	from := calfilter.StartOfDay(now)
	to := calfilter.EndOfDayIfMidnight(calfilter.StartOfDay(now.AddDate(0, 0, days)))
	events, err := s.cal.Events(from, to)
	if err != nil {
		return errResult[ListEventsResult]("upstream", err.Error())
	}
	sortEventsBy(events, "start")
	return okResult(ListEventsResult{Events: EventsToJSON(events), Count: len(events)})
}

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

func (s *Server) registerEventWriteTools() {
	s.registerCreateEvent()
	s.registerUpdateEvent()
	s.registerDeleteEvent()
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
	if args.Start == "" {
		return errResult[EventResult]("invalid_args", "start is required")
	}
	if !args.AllDay && args.End == "" {
		return errResult[EventResult]("invalid_args", "end is required for non-all-day events")
	}
	start, err := dateparser.ParseDate(args.Start)
	if err != nil {
		return errResult[EventResult]("invalid_args", "invalid start: "+err.Error())
	}
	var end time.Time
	if args.End == "" {
		// All-day with implied end: same as start (EventKit will treat the
		// event as occupying that day).
		end = start
	} else {
		end, err = dateparser.ParseDate(args.End)
		if err != nil {
			return errResult[EventResult]("invalid_args", "invalid end: "+err.Error())
		}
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
