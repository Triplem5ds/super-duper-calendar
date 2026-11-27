package validate

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"superduper/internal/model"
	"superduper/internal/repo"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func str(s string) *string { return &s }

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func cf(id, start, end string) model.Event {
	return model.Event{ID: "cf-x7q2:" + id, JobID: "cf-x7q2", Title: "Contest " + id, Start: start, End: end, Reminders: []int{30}}
}

// base returns a valid snapshot: one job with a past and a future event, one
// recurring manual event, one override and one cancel.
func base() *repo.Snapshot {
	gold := model.Event{ID: "gold-a8c4", JobID: model.ManualJobID, Title: "Gold check",
		Start: "2026-11-01T09:50:00+02:00", End: "2026-11-01T10:00:00+02:00",
		RRule: str("FREQ=DAILY"), TZ: str("Africa/Cairo"), Reminders: []int{0}}
	return &repo.Snapshot{
		SchemaVersion: "1",
		Requests:      map[string][]byte{"cf-x7q2": []byte("contests")},
		Jobs:          map[string]model.Job{"cf-x7q2": {ID: "cf-x7q2", Status: "active", Cadence: "daily"}},
		Events: map[string][]model.Event{"cf-x7q2": {
			cf("1", "2026-11-27T16:35:00+02:00", "2026-11-27T18:35:00+02:00"), // past
			cf("2", "2026-11-30T16:35:00+02:00", "2026-11-30T18:35:00+02:00"), // future
		}},
		Manual:    []model.Event{gold},
		Overrides: map[string]model.Override{"cf-x7q2:2": {"reminders": raw([]int{60})}},
		Cancelled: []string{"gold-a8c4@2026-12-25"},
	}
}

func clone(s *repo.Snapshot) *repo.Snapshot {
	b, _ := json.Marshal(s)
	var c repo.Snapshot
	_ = json.Unmarshal(b, &c)
	return &c
}

func count(r Report, sev Severity) int {
	n := 0
	for _, i := range r.Issues {
		if i.Severity == sev {
			n++
		}
	}
	return n
}

func wantOneError(t *testing.T, r Report, substr string) {
	t.Helper()
	if count(r, Error) != 1 {
		t.Fatalf("want exactly 1 error, got:\n%s", r)
	}
	if !strings.Contains(r.String(), substr) {
		t.Errorf("report %q does not mention %q", r.String(), substr)
	}
}

func TestValidateCleanSnapshot(t *testing.T) {
	if r := Validate(base(), base(), now); len(r.Issues) != 0 {
		t.Fatalf("want no issues, got:\n%s", r)
	}
}

func TestValidateFileErrorIsError(t *testing.T) {
	s := base()
	s.FileErrors = []repo.FileError{{Path: "manual.json", Err: errors.New("bad json")}}
	wantOneError(t, Validate(s, nil, now), "manual.json")
}

func TestValidateSchemaVersion(t *testing.T) {
	s := base()
	s.SchemaVersion = "2"
	wantOneError(t, Validate(s, nil, now), "schema_version")
}

func TestValidateIDPrefix(t *testing.T) {
	s := base()
	s.Events["cf-x7q2"][1].ID = "codeforces:2087"
	wantOneError(t, Validate(s, nil, now), "codeforces:2087")
}

func TestValidateJobIDMatchesFile(t *testing.T) {
	s := base()
	s.Events["cf-x7q2"][1].JobID = "other"
	s.Events["cf-x7q2"][1].ID = "other:2"
	if r := Validate(s, nil, now); count(r, Error) == 0 {
		t.Fatal("want an error for job_id not matching the file")
	}
}

func TestValidateManualJobID(t *testing.T) {
	s := base()
	s.Manual[0].JobID = "x"
	wantOneError(t, Validate(s, nil, now), "manual")
}

func TestValidateAllDayEndMustBeAfterStart(t *testing.T) {
	s := base()
	s.Manual = append(s.Manual, model.Event{ID: "m-xmas", JobID: model.ManualJobID, Title: "Xmas",
		AllDay: true, Start: "2026-12-25", End: "2026-12-25"})
	r := Validate(s, nil, now)
	wantOneError(t, r, "end is exclusive")
	if r.Issues[0].EventID != "m-xmas" {
		t.Errorf("EventID = %q, want m-xmas", r.Issues[0].EventID)
	}
}

func TestValidateTimedEndMustBeAfterStart(t *testing.T) {
	s := base()
	s.Events["cf-x7q2"][1].End = s.Events["cf-x7q2"][1].Start
	wantOneError(t, Validate(s, nil, now), "cf-x7q2:2")
}

func TestValidateBadTime(t *testing.T) {
	s := base()
	s.Events["cf-x7q2"][1].Start = "2026-11-30 16:35"
	wantOneError(t, Validate(s, nil, now), "cf-x7q2:2")
}

func TestValidateRRuleNeedsTZ(t *testing.T) {
	s := base()
	s.Manual[0].TZ = nil
	wantOneError(t, Validate(s, nil, now), "tz")
}

func TestValidateBadRRule(t *testing.T) {
	s := base()
	s.Manual[0].RRule = str("FREQ=SOMETIMES")
	wantOneError(t, Validate(s, nil, now), "rrule")
}

func TestValidateBadTZ(t *testing.T) {
	s := base()
	s.Manual[0].TZ = str("Mars/Base")
	wantOneError(t, Validate(s, nil, now), "Mars/Base")
}

func TestValidateNegativeReminder(t *testing.T) {
	s := base()
	s.Manual[0].Reminders = []int{-5}
	wantOneError(t, Validate(s, nil, now), "reminder")
}

func TestValidateEmptyTitle(t *testing.T) {
	s := base()
	s.Manual[0].Title = ""
	wantOneError(t, Validate(s, nil, now), "title")
}

func TestValidateDuplicateIDs(t *testing.T) {
	s := base()
	s.Events["cf-x7q2"] = append(s.Events["cf-x7q2"], s.Events["cf-x7q2"][1])
	wantOneError(t, Validate(s, nil, now), "duplicate")
}

func TestValidatePartialTimingOverride(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = model.Override{"start": raw("2026-11-30T18:00:00+02:00")}
	wantOneError(t, Validate(s, nil, now), "timing")
}

func TestValidateUnknownOverrideField(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = model.Override{"color": raw("red")}
	wantOneError(t, Validate(s, nil, now), "color")
}

func TestValidateOverrideBadValue(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = model.Override{"reminders": raw("sixty")}
	wantOneError(t, Validate(s, nil, now), "reminders")
}

func TestValidateDroppedPastEvent(t *testing.T) {
	prev := base()
	cur := clone(prev)
	cur.Events["cf-x7q2"] = cur.Events["cf-x7q2"][1:] // drop past cf-x7q2:1
	wantOneError(t, Validate(cur, prev, now), "cf-x7q2:1")

	delete(cur.Requests, "cf-x7q2") // job deleted: dropping its history is fine
	cur.Overrides = map[string]model.Override{}
	if r := Validate(cur, prev, now); count(r, Error) != 0 {
		t.Errorf("want no errors after job deletion, got:\n%s", r)
	}
}

func TestValidateDroppedFutureEventIsFine(t *testing.T) {
	prev := base()
	cur := clone(prev)
	cur.Events["cf-x7q2"] = cur.Events["cf-x7q2"][:1] // drop future cf-x7q2:2
	cur.Overrides = map[string]model.Override{}
	if r := Validate(cur, prev, now); len(r.Issues) != 0 {
		t.Errorf("want no issues, got:\n%s", r)
	}
}

func TestValidateIDDriftWarning(t *testing.T) {
	prev := base()
	prev.Requests["gta-k3f9"] = []byte("gta")
	prev.Events["gta-k3f9"] = []model.Event{{ID: "gta-k3f9:buy-day", JobID: "gta-k3f9", Title: "Buy",
		AllDay: true, Start: "2027-05-26", End: "2027-05-27"}}
	prev.Cancelled = append(prev.Cancelled, "gta-k3f9:buy-day")
	cur := clone(prev)
	cur.Events["gta-k3f9"][0].ID = "gta-k3f9:release-day"
	r := Validate(cur, prev, now)
	if count(r, Warning) != 1 || r.HasErrors() {
		t.Fatalf("want exactly 1 warning and no errors, got:\n%s", r)
	}
	if !strings.Contains(r.String(), "gta-k3f9:buy-day") {
		t.Errorf("warning should name the vanished ID: %s", r)
	}
}

func TestValidateReminderLimitsWarn(t *testing.T) {
	s := base()
	s.Manual[0].Reminders = []int{0, 5, 10, 15, 20, 25}
	r := Validate(s, nil, now)
	if count(r, Warning) != 1 || r.HasErrors() {
		t.Fatalf("want 1 warning and no errors, got:\n%s", r)
	}
	s.Manual[0].Reminders = []int{50000}
	if r := Validate(s, nil, now); count(r, Warning) != 1 || r.HasErrors() {
		t.Fatalf("want 1 warning for a reminder over 4 weeks, got:\n%s", r)
	}
}

func TestReportString(t *testing.T) {
	r := Report{Issues: []Issue{{Severity: Error, File: "events/x.json", EventID: "x:1", Msg: "bad"}}}
	if got := r.String(); got != "ERROR events/x.json x:1: bad\n" {
		t.Errorf("String = %q", got)
	}
}

// Final review fixes.

func timingOverride(start, end string, rrule, tz any) model.Override {
	return model.Override{"start": raw(start), "end": raw(end), "all_day": raw(false), "rrule": raw(rrule), "tz": raw(tz)}
}

func TestValidateOverrideGarbageStart(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = timingOverride("garbage", "2026-11-30T18:35:00+02:00", nil, nil)
	wantOneError(t, Validate(s, nil, now), "overrides.json")
}

func TestValidateOverrideEndBeforeStart(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = timingOverride("2026-11-30T18:00:00+02:00", "2026-11-30T17:00:00+02:00", nil, nil)
	wantOneError(t, Validate(s, nil, now), "end must be after start")
}

func TestValidateOverrideRRuleWithoutTZ(t *testing.T) {
	s := base()
	s.Overrides["cf-x7q2:2"] = timingOverride("2026-11-30T16:35:00+02:00", "2026-11-30T18:35:00+02:00", "FREQ=DAILY", nil)
	wantOneError(t, Validate(s, nil, now), "needs tz")
}

func TestValidateRRuleRejectsWhatGoogleRejects(t *testing.T) {
	for _, rr := range []string{"DTSTART:20261101T095000;FREQ=DAILY", "FREQ=DAILY;COUNT=0", "FREQ=DAILY\nRRULE:FREQ=WEEKLY"} {
		s := base()
		s.Manual[0].RRule = str(rr)
		r := Validate(s, nil, now)
		if count(r, Error) != 1 || !strings.Contains(r.String(), "rrule") {
			t.Errorf("rrule %q: want one rrule error, got:\n%s", rr, r)
		}
	}
}

func TestValidateJobFrontMatter(t *testing.T) {
	for name, j := range map[string]model.Job{
		"bad cadence": {ID: "cf-x7q2", Status: "active", Cadence: "Daily"},
		"bad status":  {ID: "cf-x7q2", Status: "running", Cadence: "daily"},
		"id mismatch": {ID: "other", Status: "active", Cadence: "daily"},
	} {
		s := base()
		s.Jobs["cf-x7q2"] = j
		r := Validate(s, nil, now)
		if count(r, Error) != 1 || !strings.Contains(r.String(), "jobs/cf-x7q2.md") {
			t.Errorf("%s: want one error on jobs/cf-x7q2.md, got:\n%s", name, r)
		}
	}
}
