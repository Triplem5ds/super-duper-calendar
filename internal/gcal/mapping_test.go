package gcal

import (
	"reflect"
	"regexp"
	"testing"

	"superduper/internal/merge"
	"superduper/internal/model"
)

func str(s string) *string { return &s }

func specEvent() merge.Item {
	return merge.Item{Event: model.Event{
		ID: "codeforces-x7q2:2087", JobID: "codeforces-x7q2", Title: "Codeforces Round 1012 (Div. 2)",
		Start: "2026-11-29T16:35:00+02:00", End: "2026-11-29T18:35:00+02:00",
		Reminders: []int{30}, URL: "https://codeforces.com/contest/2087",
	}}
}

func gold() merge.Item {
	return merge.Item{Event: model.Event{
		ID: "gold-check-a8c4", JobID: model.ManualJobID, Title: "Gold market check",
		Start: "2026-04-01T09:50:00+02:00", End: "2026-04-01T10:00:00+02:00",
		RRule: str("FREQ=DAILY"), TZ: str("Africa/Cairo"), Reminders: []int{0},
	}}
}

func TestToGoogleTimed(t *testing.T) {
	g, warns, err := ToGoogle(specEvent())
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v", warns)
	}
	if g.Summary != "Codeforces Round 1012 (Div. 2)" {
		t.Errorf("Summary = %q", g.Summary)
	}
	if g.Start.DateTime != "2026-11-29T16:35:00+02:00" || g.End.DateTime != "2026-11-29T18:35:00+02:00" {
		t.Errorf("Start/End = %q/%q", g.Start.DateTime, g.End.DateTime)
	}
	if g.Description != "https://codeforces.com/contest/2087" {
		t.Errorf("Description = %q", g.Description)
	}
	if g.Reminders == nil || g.Reminders.UseDefault || len(g.Reminders.Overrides) != 1 ||
		g.Reminders.Overrides[0].Minutes != 30 || g.Reminders.Overrides[0].Method != "popup" {
		t.Errorf("Reminders = %+v", g.Reminders)
	}
	if g.ExtendedProperties.Private[PropID] != "codeforces-x7q2:2087" {
		t.Errorf("PropID = %q", g.ExtendedProperties.Private[PropID])
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(g.ExtendedProperties.Private[PropHash]) {
		t.Errorf("PropHash = %q", g.ExtendedProperties.Private[PropHash])
	}
}

func TestToGoogleDescriptionJoinsURLAndNotes(t *testing.T) {
	it := specEvent()
	it.Notes = "Div. 2 only"
	g, _, _ := ToGoogle(it)
	if g.Description != "https://codeforces.com/contest/2087\n\nDiv. 2 only" {
		t.Errorf("Description = %q", g.Description)
	}
}

func TestToGoogleAllDay(t *testing.T) {
	it := merge.Item{Event: model.Event{ID: "m1", JobID: model.ManualJobID, Title: "Xmas",
		AllDay: true, Start: "2026-12-25", End: "2026-12-26"}}
	g, _, err := ToGoogle(it)
	if err != nil {
		t.Fatal(err)
	}
	if g.Start.Date != "2026-12-25" || g.End.Date != "2026-12-26" || g.Start.DateTime != "" {
		t.Errorf("Start=%+v End=%+v", g.Start, g.End)
	}
}

func TestToGoogleRecurring(t *testing.T) {
	g, _, err := ToGoogle(gold())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.Recurrence, []string{"RRULE:FREQ=DAILY"}) {
		t.Errorf("Recurrence = %v", g.Recurrence)
	}
	if g.Start.TimeZone != "Africa/Cairo" || g.End.TimeZone != "Africa/Cairo" {
		t.Errorf("TimeZone = %q/%q", g.Start.TimeZone, g.End.TimeZone)
	}
}

func TestToGoogleExDateUsesWallClockInTZ(t *testing.T) {
	it := gold()
	it.ExDates = []string{"2026-07-10"} // summer: Cairo is on DST
	g, _, err := ToGoogle(it)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Recurrence) != 2 || g.Recurrence[1] != "EXDATE;TZID=Africa/Cairo:20260710T095000" {
		t.Errorf("Recurrence = %v", g.Recurrence)
	}
}

func TestToGoogleExDateAllDay(t *testing.T) {
	it := merge.Item{Event: model.Event{ID: "m1", JobID: model.ManualJobID, Title: "Weekly",
		AllDay: true, Start: "2026-12-04", End: "2026-12-05", RRule: str("FREQ=WEEKLY"), TZ: str("Africa/Cairo")},
		ExDates: []string{"2026-12-25"}}
	g, _, _ := ToGoogle(it)
	if len(g.Recurrence) != 2 || g.Recurrence[1] != "EXDATE;VALUE=DATE:20261225" {
		t.Errorf("Recurrence = %v", g.Recurrence)
	}
}

func TestToGoogleClipsReminders(t *testing.T) {
	it := specEvent()
	it.Reminders = []int{0, 5, 10, 15, 20, 25, 50000}
	g, warns, err := ToGoogle(it)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, o := range g.Reminders.Overrides {
		got = append(got, o.Minutes)
	}
	if !reflect.DeepEqual(got, []int64{0, 5, 10, 15, 20}) {
		t.Errorf("overrides = %v, want [0 5 10 15 20]", got)
	}
	if len(warns) != 2 {
		t.Errorf("warnings = %v, want 2", warns)
	}
}

func TestToGoogleHashChangesWithContent(t *testing.T) {
	a, _, _ := ToGoogle(specEvent())
	b, _, _ := ToGoogle(specEvent())
	if a.ExtendedProperties.Private[PropHash] != b.ExtendedProperties.Private[PropHash] {
		t.Error("identical input gave different hashes")
	}
	it := specEvent()
	it.Title = "Renamed"
	c, _, _ := ToGoogle(it)
	if a.ExtendedProperties.Private[PropHash] == c.ExtendedProperties.Private[PropHash] {
		t.Error("different title gave the same hash")
	}
}

func TestToGoogleRejectsBadTimes(t *testing.T) {
	it := specEvent()
	it.Start = "nope"
	if _, _, err := ToGoogle(it); err == nil {
		t.Error("want error for unparseable start")
	}
}
