package mcp

import (
	"errors"
	"fmt"
	"strings"

	eventkit "github.com/BRO3886/go-eventkit"
	"github.com/BRO3886/go-eventkit/calendar"
	"github.com/BRO3886/go-eventkit/dateparser"
)

// parseRecurrence converts MCP recurrence args into an eventkit RecurrenceRule
// slice. Returns nil when args is nil or args.Frequency is empty. Errors are
// returned for unknown frequencies, mutually-exclusive options, and any rule
// that fails go-eventkit's Validate().
func parseRecurrence(args *RecurrenceArgs) ([]eventkit.RecurrenceRule, error) {
	if args == nil || args.Frequency == "" {
		return nil, nil
	}
	interval := args.Interval
	if interval < 1 {
		interval = 1
	}
	if args.Count > 0 && args.Until != "" {
		return nil, errors.New("recurrence.count and recurrence.until are mutually exclusive")
	}

	var rule eventkit.RecurrenceRule
	switch strings.ToLower(args.Frequency) {
	case "daily":
		rule = eventkit.Daily(interval)
	case "weekly":
		days, err := weekdaysFromArgs(args.ByDay)
		if err != nil {
			return nil, err
		}
		rule = eventkit.Weekly(interval, days...)
	case "monthly":
		rule = eventkit.Monthly(interval)
	case "yearly":
		rule = eventkit.Yearly(interval)
	default:
		return nil, fmt.Errorf("recurrence.frequency must be daily, weekly, monthly, or yearly (got %q)", args.Frequency)
	}

	if args.Until != "" {
		t, err := dateparser.ParseDate(args.Until)
		if err != nil {
			return nil, fmt.Errorf("invalid recurrence.until: %w", err)
		}
		rule = rule.Until(t)
	}
	if args.Count > 0 {
		rule = rule.Count(args.Count)
	}

	if err := rule.Validate(); err != nil {
		return nil, fmt.Errorf("invalid recurrence rule: %w", err)
	}
	return []eventkit.RecurrenceRule{rule}, nil
}

var weekdayLookup = map[string]eventkit.Weekday{
	"su": eventkit.Sunday, "sun": eventkit.Sunday, "sunday": eventkit.Sunday,
	"mo": eventkit.Monday, "mon": eventkit.Monday, "monday": eventkit.Monday,
	"tu": eventkit.Tuesday, "tue": eventkit.Tuesday, "tuesday": eventkit.Tuesday,
	"we": eventkit.Wednesday, "wed": eventkit.Wednesday, "wednesday": eventkit.Wednesday,
	"th": eventkit.Thursday, "thu": eventkit.Thursday, "thursday": eventkit.Thursday,
	"fr": eventkit.Friday, "fri": eventkit.Friday, "friday": eventkit.Friday,
	"sa": eventkit.Saturday, "sat": eventkit.Saturday, "saturday": eventkit.Saturday,
}

func weekdaysFromArgs(in []string) ([]eventkit.Weekday, error) {
	out := make([]eventkit.Weekday, 0, len(in))
	for _, s := range in {
		key := strings.ToLower(strings.TrimSpace(s))
		w, ok := weekdayLookup[key]
		if !ok {
			return nil, fmt.Errorf("unknown weekday: %q", s)
		}
		out = append(out, w)
	}
	return out, nil
}

// parseAlerts converts ["15m","1h","1d"] strings into calendar.Alert values
// with negative RelativeOffset (i.e., alerts fire before the event start).
// Uses dateparser.ParseAlertDuration to match the CLI: accepts "1h", "30m",
// "1d", "2h30m", etc.
func parseAlerts(in []string) ([]calendar.Alert, error) {
	out := make([]calendar.Alert, 0, len(in))
	for _, s := range in {
		d, err := dateparser.ParseAlertDuration(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("invalid alert offset %q: %w", s, err)
		}
		out = append(out, calendar.Alert{RelativeOffset: -d})
	}
	return out, nil
}
