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
