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

// GetEventArgs is the input for the get_event tool.
type GetEventArgs struct {
	EventID string `json:"event_id" jsonschema:"Event identifier (full or partial UUID prefix). Required."`
}

// GetEventResult wraps a single event.
type GetEventResult struct {
	Event EventJSON `json:"event"`
}

// SearchEventsArgs is the input for the search_events tool.
type SearchEventsArgs struct {
	Query string `json:"query" jsonschema:"Substring to match against title, location, notes. Required."`
	From  string `json:"from,omitempty" jsonschema:"Start of search range. Defaults to start of today."`
	To    string `json:"to,omitempty" jsonschema:"End of search range. Defaults to from + 90 days."`
}

// UpcomingEventsArgs is the input for the upcoming_events tool.
type UpcomingEventsArgs struct {
	Days int `json:"days,omitempty" jsonschema:"Number of days from now to include. Defaults to 7."`
}

// ListCalendarsResult is the structured output of list_calendars.
type ListCalendarsResult struct {
	Calendars []CalendarJSON `json:"calendars"`
	Count     int            `json:"count"`
}

// ExportEventsArgs is the input for the export_events tool.
type ExportEventsArgs struct {
	Format          string   `json:"format" jsonschema:"Output format: json, csv, or ics. Required."`
	From            string   `json:"from,omitempty" jsonschema:"Start date — see list_events."`
	To              string   `json:"to,omitempty" jsonschema:"End date — see list_events."`
	Calendar        []string `json:"calendar,omitempty"`
	ExcludeCalendar []string `json:"exclude_calendar,omitempty"`
}

// ExportEventsResult is the structured output of export_events.
type ExportEventsResult struct {
	Format string `json:"format"`
	Count  int    `json:"count"`
	Data   string `json:"data"`
}
