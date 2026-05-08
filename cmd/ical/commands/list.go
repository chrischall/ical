package commands

import (
	"fmt"
	"sort"
	"time"

	"github.com/BRO3886/go-eventkit/calendar"
	"github.com/BRO3886/go-eventkit/dateparser"
	"github.com/BRO3886/ical/internal/calfilter"
	"github.com/BRO3886/ical/internal/ui"
	"github.com/spf13/cobra"
)

var (
	listFrom            string
	listTo              string
	listCalendars       []string
	listCalendarID      string
	listSearch          string
	listAllDay          bool
	listSort            string
	listLimit           int
	listExcludeCalendar []string
	listAttendee        string
	listNoRecurring     bool
)

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls", "events"},
	Short:   "List events in a date range",
	Long:    "List events within a date range. Defaults to today if no range specified.",
	RunE: func(cmd *cobra.Command, args []string) error {
		now := time.Now()

		from := calfilter.StartOfDay(now)
		if listFrom != "" {
			t, err := dateparser.ParseDate(listFrom)
			if err != nil {
				return fmt.Errorf("invalid --from date: %w", err)
			}
			from = t
		}

		to := from.Add(24 * time.Hour)
		if listTo != "" {
			t, err := dateparser.ParseDate(listTo)
			if err != nil {
				return fmt.Errorf("invalid --to date: %w", err)
			}
			to = calfilter.EndOfDayIfMidnight(t)
		}

		return listEvents(from, to)
	},
}

func init() {
	listCmd.Flags().StringVarP(&listFrom, "from", "f", "", "Start date (natural language or ISO 8601)")
	listCmd.Flags().StringVarP(&listTo, "to", "t", "", "End date (natural language or ISO 8601)")
	listCmd.Flags().StringArrayVarP(&listCalendars, "calendar", "c", nil, "Filter by calendar name (repeatable)")
	listCmd.Flags().StringVar(&listCalendarID, "calendar-id", "", "Filter by calendar ID")
	listCmd.Flags().StringVarP(&listSearch, "search", "s", "", "Search title, location, notes")
	listCmd.Flags().BoolVar(&listAllDay, "all-day", false, "Show only all-day events")
	listCmd.Flags().StringVar(&listSort, "sort", "start", "Sort by: start, end, title, calendar")
	listCmd.Flags().IntVarP(&listLimit, "limit", "n", 0, "Max events to display")
	listCmd.Flags().StringArrayVar(&listExcludeCalendar, "exclude-calendar", nil, "Exclude calendars by name (repeatable)")
	listCmd.Flags().StringVarP(&listAttendee, "attendee", "a", "", "Filter by attendee or organizer name/email")
	listCmd.Flags().BoolVar(&listNoRecurring, "no-recurring", false, "Hide recurring events")

	rootCmd.AddCommand(listCmd)
}

func listEvents(from, to time.Time) error {
	client, err := calendar.New()
	if err != nil {
		return handleClientError(err)
	}

	opts := buildListOptions()
	events, err := client.Events(from, to, opts...)
	if err != nil {
		return fmt.Errorf("failed to list events: %w", err)
	}

	if listAllDay {
		filtered := make([]calendar.Event, 0)
		for _, e := range events {
			if e.AllDay {
				filtered = append(filtered, e)
			}
		}
		events = filtered
	}

	events = calfilter.FilterExcludedCalendars(events, listExcludeCalendar)

	if listNoRecurring {
		events = calfilter.FilterRecurring(events)
	}

	if listAttendee != "" {
		filtered := make([]calendar.Event, 0, len(events))
		for _, e := range events {
			if calfilter.AttendeeMatches(e, listAttendee) {
				filtered = append(filtered, e)
			}
		}
		events = filtered
	}

	sortEvents(events, listSort)

	if listLimit > 0 && len(events) > listLimit {
		events = events[:listLimit]
	}

	ui.PrintEvents(events, outputFormat)
	return nil
}

func buildListOptions() []calendar.ListOption {
	var opts []calendar.ListOption
	normalized := calfilter.NormalizeCalendarNames(listCalendars)
	if len(normalized) == 1 {
		opts = append(opts, calendar.WithCalendar(normalized[0]))
	} else if len(normalized) > 1 {
		opts = append(opts, calendar.WithCalendars(normalized))
	}
	if listCalendarID != "" {
		opts = append(opts, calendar.WithCalendarID(listCalendarID))
	}
	if listSearch != "" {
		opts = append(opts, calendar.WithSearch(listSearch))
	}
	return opts
}

func sortEvents(events []calendar.Event, sortBy string) {
	switch sortBy {
	case "end":
		sort.Slice(events, func(i, j int) bool {
			return events[i].EndDate.Before(events[j].EndDate)
		})
	case "title":
		sort.Slice(events, func(i, j int) bool {
			return events[i].Title < events[j].Title
		})
	case "calendar":
		sort.Slice(events, func(i, j int) bool {
			return events[i].Calendar < events[j].Calendar
		})
	default: // "start"
		sort.Slice(events, func(i, j int) bool {
			return events[i].StartDate.Before(events[j].StartDate)
		})
	}
}

