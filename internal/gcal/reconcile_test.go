package gcal

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/api/calendar/v3"

	"superduper/internal/merge"
	"superduper/internal/model"
)

type call struct{ op, calID, id string }

// fakeAPI is an in-memory calendar that records every call.
type fakeAPI struct {
	events    []*calendar.Event
	calls     []call
	next      int
	insertErr error
	summary   string
}

func (f *fakeAPI) Summary(_ context.Context, calID string) (string, error) {
	f.calls = append(f.calls, call{"summary", calID, ""})
	if f.summary == "" {
		return MirrorCalendarName, nil
	}
	return f.summary, nil
}

func (f *fakeAPI) List(_ context.Context, calID string) ([]*calendar.Event, error) {
	f.calls = append(f.calls, call{"list", calID, ""})
	return append([]*calendar.Event(nil), f.events...), nil
}

func (f *fakeAPI) Insert(_ context.Context, calID string, ev *calendar.Event) error {
	f.calls = append(f.calls, call{"insert", calID, ""})
	if f.insertErr != nil {
		return f.insertErr
	}
	f.next++
	cp := *ev
	cp.Id = fmt.Sprintf("g%d", f.next)
	f.events = append(f.events, &cp)
	return nil
}

func (f *fakeAPI) Update(_ context.Context, calID, id string, ev *calendar.Event) error {
	f.calls = append(f.calls, call{"update", calID, id})
	for i, e := range f.events {
		if e.Id == id {
			cp := *ev
			cp.Id = id
			f.events[i] = &cp
		}
	}
	return nil
}

func (f *fakeAPI) Delete(_ context.Context, calID, id string) error {
	f.calls = append(f.calls, call{"delete", calID, id})
	for i, e := range f.events {
		if e.Id == id {
			f.events = append(f.events[:i], f.events[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeAPI) count(op string) int {
	n := 0
	for _, c := range f.calls {
		if c.op == op {
			n++
		}
	}
	return n
}

func item(id, title string) merge.Item {
	return merge.Item{Event: model.Event{ID: id, JobID: "j", Title: title,
		Start: "2026-11-29T16:35:00+02:00", End: "2026-11-29T18:35:00+02:00", Reminders: []int{30}}}
}

func TestReconcileInsertsIntoEmpty(t *testing.T) {
	f := &fakeAPI{}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:2", "B")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 2 || f.count("insert") != 2 {
		t.Errorf("res = %+v, inserts = %d", res, f.count("insert"))
	}
}

func TestReconcileUnchangedWhenHashMatches(t *testing.T) {
	f := &fakeAPI{}
	desired := []merge.Item{item("j:1", "A"), item("j:2", "B")}
	if _, err := Reconcile(context.Background(), f, "mirror", desired); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	res, err := Reconcile(context.Background(), f, "mirror", desired)
	if err != nil {
		t.Fatal(err)
	}
	if res.Unchanged != 2 || f.count("insert")+f.count("update")+f.count("delete") != 0 {
		t.Errorf("res = %+v, calls = %v", res, f.calls)
	}
}

func TestReconcileUpdatesChanged(t *testing.T) {
	f := &fakeAPI{}
	_, _ = Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A renamed")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || f.events[0].Summary != "A renamed" {
		t.Errorf("res = %+v, summary = %q", res, f.events[0].Summary)
	}
}

func TestReconcileDeletesRemoved(t *testing.T) {
	f := &fakeAPI{}
	_, _ = Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:2", "B")})
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 1 || len(f.events) != 1 {
		t.Errorf("res = %+v, left = %d", res, len(f.events))
	}
}

func TestReconcileDeletesUnknownAndDuplicates(t *testing.T) {
	g, _, _ := ToGoogle(item("j:1", "A"))
	dup1, dup2 := *g, *g
	dup1.Id, dup2.Id = "d1", "d2"
	f := &fakeAPI{events: []*calendar.Event{
		{Id: "hand", Summary: "added by hand in Google"},
		&dup1, &dup2,
	}}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 2 || len(f.events) != 1 || f.events[0].Id != "d1" {
		t.Errorf("res = %+v, events = %v", res, f.events)
	}
}

func TestReconcileStopsOnAPIError(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeAPI{insertErr: boom}
	_, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:2", "B")})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapping boom", err)
	}
	if f.count("insert") != 1 {
		t.Errorf("inserts = %d, want 1 (stop at first error)", f.count("insert"))
	}
}

func TestReconcileOnlyTouchesGivenCalendar(t *testing.T) {
	f := &fakeAPI{events: []*calendar.Event{{Id: "hand"}}}
	_, _ = Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	for _, c := range f.calls {
		if c.calID != "mirror" {
			t.Errorf("call %+v used another calendar", c)
		}
	}
}

func TestReconcileCollectsMappingWarnings(t *testing.T) {
	it := item("j:1", "A")
	it.Reminders = []int{50000}
	res, err := Reconcile(context.Background(), &fakeAPI{}, "mirror", []merge.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 {
		t.Errorf("warnings = %v, want 1", res.Warnings)
	}
}

func TestReconcileRecreatesSeriesWithPhoneEditedOccurrence(t *testing.T) {
	it := item("j:1", "Daily check")
	it.RRule, it.TZ = str("FREQ=DAILY"), str("Africa/Cairo")
	f := &fakeAPI{}
	if _, err := Reconcile(context.Background(), f, "mirror", []merge.Item{it}); err != nil {
		t.Fatal(err)
	}
	master := f.events[0]
	// The owner edits one occurrence on the phone: Google adds an exception that
	// carries the master's private properties. List order must not matter.
	exc := *master
	exc.Id, exc.RecurringEventId, exc.Summary = "exc1", master.Id, "edited on phone"
	f.events = []*calendar.Event{&exc, master}
	f.calls = nil

	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.events) != 1 || f.events[0].RecurringEventId != "" || f.events[0].Summary != "Daily check" {
		t.Fatalf("want only a fresh master left, got %+v", f.events)
	}
	if res.Updated != 1 || res.Deleted != 0 {
		t.Errorf("res = %+v, want the series counted as one update", res)
	}
}

func TestReconcileIgnoresExceptionsWhenCountingDuplicates(t *testing.T) {
	it := item("j:1", "Daily check")
	it.RRule, it.TZ = str("FREQ=DAILY"), str("Africa/Cairo")
	g, _, _ := ToGoogle(it)
	g.Id = "m1"
	exc := *g
	exc.Id, exc.RecurringEventId = "exc1", "m1"
	f := &fakeAPI{events: []*calendar.Event{&exc, g}}
	if _, err := Reconcile(context.Background(), f, "mirror", []merge.Item{it}); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if c.op == "delete" && c.id == "m1" && f.count("insert") == 0 {
			t.Error("master deleted and not re-inserted: the series would vanish")
		}
	}
	if len(f.events) != 1 {
		t.Errorf("events = %d, want 1", len(f.events))
	}
}

func TestCheckMirrorRefusesOtherCalendars(t *testing.T) {
	ctx := context.Background()
	for _, id := range []string{"primary", "owner@gmail.com", ""} {
		if err := CheckMirror(ctx, &fakeAPI{}, id); err == nil {
			t.Errorf("CheckMirror(%q) = nil, want refusal", id)
		}
	}
	if err := CheckMirror(ctx, &fakeAPI{summary: "Work"}, "abc@group.calendar.google.com"); err == nil {
		t.Error("calendar named Work accepted as the mirror")
	}
	if err := CheckMirror(ctx, &fakeAPI{}, "abc@group.calendar.google.com"); err != nil {
		t.Errorf("real mirror refused: %v", err)
	}
}
