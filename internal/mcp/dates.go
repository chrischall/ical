package mcp

import (
	"fmt"
	"time"

	"github.com/BRO3886/go-eventkit/dateparser"

	"github.com/BRO3886/ical/internal/calfilter"
)

// parseRange resolves the from/to args of an event-listing tool. Empty `from`
// defaults to the start of today; empty `to` defaults to `from + 7 days` (a
// wider window than the CLI's 1-day default, since MCP callers are typically
// LLMs that prefer one broader query over multiple narrow ones). A `to` that
// parses to midnight is bumped to end-of-day (matching CLI semantics).
func parseRange(from, to string) (time.Time, time.Time, error) {
	now := time.Now()
	start := calfilter.StartOfDay(now)
	if from != "" {
		t, err := dateparser.ParseDate(from)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid 'from' date: %w", err)
		}
		start = t
	}
	end := start.Add(7 * 24 * time.Hour)
	if to != "" {
		t, err := dateparser.ParseDate(to)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid 'to' date: %w", err)
		}
		end = calfilter.EndOfDayIfMidnight(t)
	}
	return start, end, nil
}
