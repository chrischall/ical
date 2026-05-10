package mcp

import (
	"context"

	"github.com/BRO3886/go-eventkit/calendar"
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
