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
