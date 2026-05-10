package mcp

import (
	"testing"
	"time"

	eventkit "github.com/BRO3886/go-eventkit"
)

func TestParseRecurrence_Nil(t *testing.T) {
	rules, err := parseRecurrence(nil)
	if err != nil {
		t.Fatalf("nil args: %v", err)
	}
	if rules != nil {
		t.Errorf("expected nil rules, got %+v", rules)
	}
}

func TestParseRecurrence_EmptyFrequency(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{})
	if err != nil {
		t.Fatalf("empty: %v", err)
	}
	if rules != nil {
		t.Errorf("expected nil rules for empty frequency, got %+v", rules)
	}
}

func TestParseRecurrence_Daily(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "daily", Interval: 2})
	if err != nil {
		t.Fatalf("daily: %v", err)
	}
	if len(rules) != 1 || rules[0].Frequency != eventkit.FrequencyDaily || rules[0].Interval != 2 {
		t.Errorf("unexpected: %+v", rules)
	}
}

func TestParseRecurrence_WeeklyWithDays(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "weekly", ByDay: []string{"MO", "WE", "FR"}})
	if err != nil {
		t.Fatalf("weekly: %v", err)
	}
	if len(rules) != 1 || rules[0].Frequency != eventkit.FrequencyWeekly {
		t.Errorf("frequency: %+v", rules)
	}
	if len(rules[0].DaysOfTheWeek) != 3 {
		t.Errorf("expected 3 days, got %d", len(rules[0].DaysOfTheWeek))
	}
}

func TestParseRecurrence_Monthly(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "monthly"})
	if err != nil {
		t.Fatalf("monthly: %v", err)
	}
	if len(rules) != 1 || rules[0].Frequency != eventkit.FrequencyMonthly || rules[0].Interval != 1 {
		t.Errorf("unexpected: %+v", rules)
	}
}

func TestParseRecurrence_Yearly(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "yearly"})
	if err != nil {
		t.Fatalf("yearly: %v", err)
	}
	if len(rules) != 1 || rules[0].Frequency != eventkit.FrequencyYearly {
		t.Errorf("unexpected: %+v", rules)
	}
}

func TestParseRecurrence_InvalidFrequency(t *testing.T) {
	_, err := parseRecurrence(&RecurrenceArgs{Frequency: "fortnightly"})
	if err == nil {
		t.Errorf("expected error for unknown frequency")
	}
}

func TestParseRecurrence_CountAndUntilMutuallyExclusive(t *testing.T) {
	_, err := parseRecurrence(&RecurrenceArgs{Frequency: "daily", Count: 5, Until: "2026-05-10"})
	if err == nil {
		t.Errorf("expected error when both count and until set")
	}
}

func TestParseRecurrence_Count(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "daily", Count: 5})
	if err != nil {
		t.Fatalf("daily count: %v", err)
	}
	if rules[0].End == nil || rules[0].End.OccurrenceCount != 5 {
		t.Errorf("expected OccurrenceCount=5, got %+v", rules[0].End)
	}
}

func TestParseRecurrence_Until(t *testing.T) {
	rules, err := parseRecurrence(&RecurrenceArgs{Frequency: "daily", Until: "2026-12-31"})
	if err != nil {
		t.Fatalf("daily until: %v", err)
	}
	if rules[0].End == nil || rules[0].End.EndDate == nil {
		t.Errorf("expected EndDate set, got %+v", rules[0].End)
	}
}

func TestWeekdaysFromArgs(t *testing.T) {
	got, err := weekdaysFromArgs([]string{"MO", "wed", "Friday"})
	if err != nil {
		t.Fatalf("%v", err)
	}
	want := []eventkit.Weekday{eventkit.Monday, eventkit.Wednesday, eventkit.Friday}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("day[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestWeekdaysFromArgs_Invalid(t *testing.T) {
	_, err := weekdaysFromArgs([]string{"MO", "garbage"})
	if err == nil {
		t.Errorf("expected error for unknown weekday")
	}
}

func TestParseAlerts(t *testing.T) {
	got, err := parseAlerts([]string{"15m", "1h", "1d"})
	if err != nil {
		t.Fatalf("%v", err)
	}
	want := []time.Duration{-15 * time.Minute, -1 * time.Hour, -24 * time.Hour}
	if len(got) != len(want) {
		t.Fatalf("length mismatch: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].RelativeOffset != want[i] {
			t.Errorf("alert[%d].RelativeOffset = %v, want %v", i, got[i].RelativeOffset, want[i])
		}
	}
}

func TestParseAlerts_Invalid(t *testing.T) {
	_, err := parseAlerts([]string{"abc"})
	if err == nil {
		t.Errorf("expected error for invalid offset")
	}
}
