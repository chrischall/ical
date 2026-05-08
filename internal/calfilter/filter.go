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
