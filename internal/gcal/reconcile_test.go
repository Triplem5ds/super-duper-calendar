package gcal

import (
	"context"
	"errors"
	"testing"

	"superduper/internal/merge"
	"superduper/internal/model"
)

type call struct{ op, calID, id string }

// fakeAPI is an in-memory calendar that records every call. Like Google, it
// stores an event at a path derived from its UID.
type fakeAPI struct {
	events  []Event
	calls   []call
	putErr  error
	summary string
}

func (f *fakeAPI) Summary(_ context.Context, calID string) (string, error) {
	f.calls = append(f.calls, call{"summary", calID, ""})
	if f.summary == "" {
		return MirrorCalendarName, nil
	}
	return f.summary, nil
}

func (f *fakeAPI) List(_ context.Context, calID string) ([]Event, error) {
	f.calls = append(f.calls, call{"list", calID, ""})
	return append([]Event(nil), f.events...), nil
}

func (f *fakeAPI) Put(_ context.Context, calID string, ev Event) error {
	f.calls = append(f.calls, call{"put", calID, ev.UID})
	if f.putErr != nil {
		return f.putErr
	}
	href := "/" + ev.UID + ".ics"
	for _, e := range f.events {
		if e.Href == href {
			panic("fake: PUT over an existing event; the reconciler must delete first")
		}
	}
	f.events = append(f.events, Event{Href: href, UID: ev.UID, Hash: ev.Hash, ICS: ev.ICS})
	return nil
}

func (f *fakeAPI) Delete(_ context.Context, calID, href string) error {
	f.calls = append(f.calls, call{"delete", calID, href})
	for i, e := range f.events {
		if e.Href == href {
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

func summary(e Event) string {
	for _, l := range lines(e.ICS) {
		if v, ok := cutPrefix(l, "SUMMARY:"); ok {
			return v
		}
	}
	return ""
}

func cutPrefix(s, p string) (string, bool) {
	if len(s) >= len(p) && s[:len(p)] == p {
		return s[len(p):], true
	}
	return "", false
}

func TestReconcileInsertsIntoEmpty(t *testing.T) {
	f := &fakeAPI{}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:2", "B")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 2 || f.count("put") != 2 {
		t.Errorf("res = %+v, puts = %d", res, f.count("put"))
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
	if res.Unchanged != 2 || f.count("put")+f.count("delete") != 0 {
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
	if res.Updated != 1 || len(f.events) != 1 || summary(f.events[0]) != "A renamed" {
		t.Errorf("res = %+v, events = %+v", res, f.events)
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
	g, _, _ := ToICal(item("j:1", "A"))
	f := &fakeAPI{events: []Event{
		{Href: "/hand.ics", UID: "hand"}, // added by hand in Google
		{Href: "/noid.ics"},              // no UID at all
		{Href: "/d1.ics", UID: g.UID, Hash: g.Hash},
		{Href: "/d2.ics", UID: g.UID, Hash: g.Hash}, // a second copy of the same event
	}}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 3 || res.Unchanged != 1 || len(f.events) != 1 || f.events[0].Href != "/d1.ics" {
		t.Errorf("res = %+v, events = %+v", res, f.events)
	}
}

func TestReconcileStopsOnAPIError(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeAPI{putErr: boom}
	_, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:2", "B")})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapping boom", err)
	}
	if f.count("put") != 1 {
		t.Errorf("puts = %d, want 1 (stop at first error)", f.count("put"))
	}
}

func TestReconcileOnlyTouchesGivenCalendar(t *testing.T) {
	f := &fakeAPI{events: []Event{{Href: "/hand.ics", UID: "hand"}}}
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

func TestReconcileRewritesSeriesWithPhoneEditedOccurrence(t *testing.T) {
	it := item("j:1", "Daily check")
	it.RRule, it.TZ = str("FREQ=DAILY"), str("Africa/Cairo")
	f := &fakeAPI{}
	if _, err := Reconcile(context.Background(), f, "mirror", []merge.Item{it}); err != nil {
		t.Fatal(err)
	}
	// The owner edits one occurrence on the phone: Google keeps it in the same
	// resource as a RECURRENCE-ID event. The content hash is unchanged.
	f.events[0].Overridden = true
	f.calls = nil

	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.events) != 1 || f.events[0].Overridden || summary(f.events[0]) != "Daily check" {
		t.Fatalf("want only a fresh series left, got %+v", f.events)
	}
	if res.Updated != 1 || res.Deleted != 0 {
		t.Errorf("res = %+v, want the series counted as one update", res)
	}
}

func TestReconcileUpdateDeletesBeforeWriting(t *testing.T) {
	f := &fakeAPI{}
	_, _ = Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	f.calls = nil
	if _, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "B")}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 || f.calls[1].op != "delete" || f.calls[2].op != "put" {
		t.Errorf("calls = %v, want list, delete, put", f.calls)
	}
}

func TestReconcileRewritesEventMissingItsHash(t *testing.T) {
	g, _, _ := ToICal(item("j:1", "A"))
	// An edit in Google that dropped the X-SDC-HASH line.
	f := &fakeAPI{events: []Event{{Href: "/" + g.UID + ".ics", UID: g.UID}}}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || len(f.events) != 1 || f.events[0].Hash != g.Hash {
		t.Errorf("res = %+v, events = %+v", res, f.events)
	}
}

func TestReconcileTwoItemsSameIDKeepsLast(t *testing.T) {
	f := &fakeAPI{}
	res, err := Reconcile(context.Background(), f, "mirror", []merge.Item{item("j:1", "A"), item("j:1", "B")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Inserted != 1 || len(f.events) != 1 || summary(f.events[0]) != "B" {
		t.Errorf("res = %+v, events = %+v", res, f.events)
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
