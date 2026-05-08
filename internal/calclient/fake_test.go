package calclient

import "testing"

// Compile-time check: FakeClient must satisfy Client.
var _ Client = (*FakeClient)(nil)

func TestFakeClient_RoundTripEvent(t *testing.T) {
	f := NewFakeClient()
	f.SeedCalendar("Work", "cal-1")
	created, err := f.CreateEvent(makeFakeCreateInput("Standup", "Work"))
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}
	if created.ID == "" {
		t.Fatalf("expected generated ID, got empty")
	}
	got, err := f.Event(created.ID)
	if err != nil {
		t.Fatalf("Event: %v", err)
	}
	if got.Title != "Standup" {
		t.Errorf("Title = %q, want Standup", got.Title)
	}
}
