package merge

import (
	"encoding/json"
	"reflect"
	"testing"

	"superduper/internal/model"
	"superduper/internal/repo"
)

func str(s string) *string { return &s }

func ev(id, job, start, end string) model.Event {
	return model.Event{ID: id, JobID: job, Title: "T " + id, Start: start, End: end, Reminders: []int{30}}
}

func snap() *repo.Snapshot {
	return &repo.Snapshot{
		Requests:  map[string][]byte{},
		Jobs:      map[string]model.Job{},
		Events:    map[string][]model.Event{},
		Overrides: map[string]model.Override{},
	}
}

func ids(items []Item) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func find(items []Item, id string) *Item {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func TestViewDropsEventsOfDeletedJobs(t *testing.T) {
	s := snap()
	s.Events["gone-1"] = []model.Event{ev("gone-1:a", "gone-1", "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00")}
	if got := View(s); len(got) != 0 {
		t.Errorf("View = %v, want empty", ids(got))
	}
}

func TestViewIncludesManual(t *testing.T) {
	s := snap()
	s.Manual = []model.Event{ev("m1", model.ManualJobID, "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00")}
	if got := ids(View(s)); !reflect.DeepEqual(got, []string{"m1"}) {
		t.Errorf("View = %v, want [m1]", got)
	}
}

func TestViewCancelsWholeEvent(t *testing.T) {
	s := snap()
	s.Requests["cf"] = []byte("r")
	s.Events["cf"] = []model.Event{
		ev("cf:1", "cf", "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00"),
		ev("cf:2", "cf", "2026-11-30T10:00:00+02:00", "2026-11-30T11:00:00+02:00"),
	}
	s.Manual = []model.Event{ev("manual-abc", model.ManualJobID, "2026-11-29T12:00:00+02:00", "2026-11-29T13:00:00+02:00")}
	s.Cancelled = []string{"cf:1", "manual-abc"}
	if got := ids(View(s)); !reflect.DeepEqual(got, []string{"cf:2"}) {
		t.Errorf("View = %v, want [cf:2]", got)
	}
}

func TestViewCancelsOccurrenceOfRecurring(t *testing.T) {
	s := snap()
	g := ev("gold-check-a8c4", model.ManualJobID, "2026-11-28T09:50:00+02:00", "2026-11-28T10:00:00+02:00")
	g.RRule, g.TZ = str("FREQ=DAILY"), str("Africa/Cairo")
	s.Manual = []model.Event{g}
	s.Cancelled = []string{"gold-check-a8c4@2026-12-25"}
	it := find(View(s), "gold-check-a8c4")
	if it == nil {
		t.Fatal("recurring event missing from view")
	}
	if !reflect.DeepEqual(it.ExDates, []string{"2026-12-25"}) {
		t.Errorf("ExDates = %v, want [2026-12-25]", it.ExDates)
	}
}

func TestViewOccurrenceKeyOnNonRecurringIsInert(t *testing.T) {
	s := snap()
	s.Requests["cf"] = []byte("r")
	s.Events["cf"] = []model.Event{ev("cf:1", "cf", "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00")}
	s.Cancelled = []string{"cf:1@2026-11-29"}
	it := find(View(s), "cf:1")
	if it == nil {
		t.Fatal("event missing; an occurrence key must not cancel a non-recurring event")
	}
	if len(it.ExDates) != 0 {
		t.Errorf("ExDates = %v, want none", it.ExDates)
	}
}

func TestViewOverrideWinsPerField(t *testing.T) {
	s := snap()
	s.Requests["cf"] = []byte("r")
	s.Events["cf"] = []model.Event{ev("cf:1", "cf", "2026-11-29T16:35:00+02:00", "2026-11-29T18:35:00+02:00")}
	s.Overrides["cf:1"] = model.Override{"reminders": raw([]int{60})}
	it := find(View(s), "cf:1")
	if !reflect.DeepEqual(it.Reminders, []int{60}) {
		t.Errorf("reminders = %v, want [60]", it.Reminders)
	}
	if it.Start != "2026-11-29T16:35:00+02:00" {
		t.Errorf("start = %q, want unchanged", it.Start)
	}
}

func TestViewTimingOverrideReplacesUnit(t *testing.T) {
	s := snap()
	s.Requests["cf"] = []byte("r")
	e := ev("cf:1", "cf", "2026-11-29T16:35:00+02:00", "2026-11-29T18:35:00+02:00")
	e.Title = "Claude's latest title"
	s.Events["cf"] = []model.Event{e}
	s.Overrides["cf:1"] = model.Override{
		"start": raw("2026-11-29T18:00:00+02:00"), "end": raw("2026-11-29T20:00:00+02:00"),
		"all_day": raw(false), "rrule": raw(nil), "tz": raw(nil),
	}
	it := find(View(s), "cf:1")
	if it.Start != "2026-11-29T18:00:00+02:00" || it.End != "2026-11-29T20:00:00+02:00" {
		t.Errorf("start/end = %q/%q, want 18:00/20:00", it.Start, it.End)
	}
	if it.Title != "Claude's latest title" {
		t.Errorf("title = %q, want Claude's value", it.Title)
	}
}

func TestViewOverrideIgnoredOnManual(t *testing.T) {
	s := snap()
	s.Manual = []model.Event{ev("m1", model.ManualJobID, "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00")}
	s.Overrides["m1"] = model.Override{"title": raw("changed")}
	if it := find(View(s), "m1"); it.Title != "T m1" {
		t.Errorf("title = %q, want unchanged", it.Title)
	}
}

func TestViewOverrideForMissingEventIsInert(t *testing.T) {
	s := snap()
	s.Overrides["nope:1"] = model.Override{"title": raw("x")}
	if got := View(s); len(got) != 0 {
		t.Errorf("View = %v, want empty", ids(got))
	}
}

func TestViewSortedByStart(t *testing.T) {
	s := snap()
	s.Manual = []model.Event{
		ev("b", model.ManualJobID, "2026-11-30T10:00:00+02:00", "2026-11-30T11:00:00+02:00"),
		ev("a", model.ManualJobID, "2026-11-29T10:00:00+02:00", "2026-11-29T11:00:00+02:00"),
	}
	if got := ids(View(s)); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("View = %v, want [a b]", got)
	}
}

func TestSplitKey(t *testing.T) {
	if id, d := SplitKey("x:1@2026-12-25"); id != "x:1" || d != "2026-12-25" {
		t.Errorf("SplitKey = %q,%q", id, d)
	}
	if id, d := SplitKey("x:1"); id != "x:1" || d != "" {
		t.Errorf("SplitKey = %q,%q", id, d)
	}
}
