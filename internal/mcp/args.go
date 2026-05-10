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

// RecurrenceArgs is the recurrence sub-input for create_event / update_event.
type RecurrenceArgs struct {
	Frequency string   `json:"frequency,omitempty" jsonschema:"daily, weekly, monthly, or yearly."`
	Interval  int      `json:"interval,omitempty" jsonschema:"Recurrence interval (every N units). Default 1."`
	Count     int      `json:"count,omitempty" jsonschema:"Stop after N occurrences (mutually exclusive with until)."`
	Until     string   `json:"until,omitempty" jsonschema:"Stop on this date (natural language or ISO 8601)."`
	ByDay     []string `json:"by_day,omitempty" jsonschema:"Days of week, e.g. ['MO','WE','FR']. Used with weekly frequency."`
}

// CreateEventArgs is the input for the create_event tool.
type CreateEventArgs struct {
	Title      string          `json:"title" jsonschema:"Event title. Required."`
	Start      string          `json:"start" jsonschema:"Start (NL or ISO 8601). Required for non-all-day events."`
	End        string          `json:"end" jsonschema:"End (NL or ISO 8601). Required for non-all-day events."`
	AllDay     bool            `json:"all_day,omitempty" jsonschema:"Mark event as all-day."`
	Calendar   string          `json:"calendar,omitempty" jsonschema:"Calendar name. Defaults to system default."`
	Location   string          `json:"location,omitempty"`
	Notes      string          `json:"notes,omitempty"`
	URL        string          `json:"url,omitempty"`
	Alerts     []string        `json:"alerts,omitempty" jsonschema:"Alert offsets like '15m', '1h', '1d'. Setting any alerts implicitly suppresses calendar defaults."`
	NoAlerts   bool            `json:"no_alerts,omitempty" jsonschema:"Save with zero alerts (suppresses calendar defaults)."`
	TimeZone   string          `json:"timezone,omitempty"`
	Recurrence *RecurrenceArgs `json:"recurrence,omitempty"`
}

// EventResult wraps a single event (used by create_event / update_event).
type EventResult struct {
	Event EventJSON `json:"event"`
}

// UpdateEventArgs is the input for the update_event tool. Only non-nil
// pointer fields modify the event; everything else is left unchanged.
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

// DeleteEventArgs is the input for the delete_event tool.
// Either EventID (single) or EventIDs (batch) — not both.
type DeleteEventArgs struct {
	EventID  string   `json:"event_id,omitempty"`
	EventIDs []string `json:"event_ids,omitempty" jsonschema:"Batch deletion. Mutually exclusive with event_id."`
	Span     string   `json:"span,omitempty" jsonschema:"For recurring: 'this' (default) or 'future'."`
}

// DeleteEventResult reports the outcome of delete_event.
type DeleteEventResult struct {
	Deleted []string          `json:"deleted"`
	Failed  map[string]string `json:"failed,omitempty"`
}

// CreateCalendarArgs is the input for the create_calendar tool.
type CreateCalendarArgs struct {
	Name   string `json:"name" jsonschema:"Display name. Required."`
	Source string `json:"source,omitempty" jsonschema:"Account source (e.g., 'iCloud'). Required by EventKit; defaults are not always available."`
	Color  string `json:"color,omitempty" jsonschema:"Hex color, e.g. '#FF6961'."`
}

// UpdateCalendarArgs is the input for the update_calendar tool.
type UpdateCalendarArgs struct {
	CalendarID string  `json:"calendar_id" jsonschema:"Calendar identifier. Required."`
	Name       *string `json:"name,omitempty"`
	Color      *string `json:"color,omitempty"`
}

// DeleteCalendarArgs is the input for the delete_calendar tool.
type DeleteCalendarArgs struct {
	CalendarID string `json:"calendar_id" jsonschema:"Calendar identifier. Required."`
}

// CalendarResult wraps a single calendar (used by create_/update_calendar).
type CalendarResult struct {
	Calendar CalendarJSON `json:"calendar"`
}

// DeleteCalendarResult reports the outcome of delete_calendar.
type DeleteCalendarResult struct {
	Deleted string `json:"deleted"`
}

// ImportEventsArgs is the input for the import_events tool.
type ImportEventsArgs struct {
	Format   string `json:"format" jsonschema:"json or csv. Required."`
	Data     string `json:"data" jsonschema:"Inline file contents. Required."`
	Calendar string `json:"calendar,omitempty" jsonschema:"Override the calendar field on every imported event."`
}

// ImportEventsResult reports the outcome of import_events.
type ImportEventsResult struct {
	Imported int      `json:"imported"`
	Errors   []string `json:"errors,omitempty"`
}
