// Package validate checks a data repo snapshot (spec "Validation").
package validate

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/teambition/rrule-go"

	"superduper/internal/merge"
	"superduper/internal/model"
	"superduper/internal/repo"
)

// Severity of an Issue.
type Severity int

const (
	Error   Severity = iota // the data must not be used
	Warning                 // shown, data still used
)

func (s Severity) String() string {
	if s == Error {
		return "ERROR"
	}
	return "WARNING"
}

// Issue is one finding.
type Issue struct {
	Severity Severity
	File     string
	EventID  string
	Msg      string
}

// Report is the result of Validate.
type Report struct{ Issues []Issue }

// HasErrors reports whether any issue is an Error.
func (r Report) HasErrors() bool {
	for _, i := range r.Issues {
		if i.Severity == Error {
			return true
		}
	}
	return false
}

// String returns one line per issue: "ERROR events/x.json cf:1: <msg>".
func (r Report) String() string {
	var b strings.Builder
	for _, i := range r.Issues {
		b.WriteString(i.Severity.String())
		if i.File != "" {
			b.WriteString(" " + i.File)
		}
		if i.EventID != "" {
			b.WriteString(" " + i.EventID)
		}
		b.WriteString(": " + i.Msg + "\n")
	}
	return b.String()
}

const (
	maxReminders       = 5
	maxReminderMinutes = 40320 // 4 weeks
)

// Validate checks cur. prev, the snapshot of the previous commit, may be nil.
func Validate(cur, prev *repo.Snapshot, now time.Time) Report {
	v := &validator{}

	for _, fe := range cur.FileErrors {
		v.add(Error, fe.Path, "", fe.Err.Error())
	}
	if cur.SchemaVersion != "1" {
		v.add(Error, "schema_version", "", fmt.Sprintf("schema_version is %q, want \"1\"", cur.SchemaVersion))
	}

	seen := map[string]bool{}
	for _, job := range sortedKeys(cur.Events) {
		file := "events/" + job + ".json"
		for _, e := range cur.Events[job] {
			if e.JobID != job {
				v.add(Error, file, e.ID, fmt.Sprintf("job_id %q does not match the file's job %q", e.JobID, job))
			} else if !strings.HasPrefix(e.ID, job+":") || len(e.ID) == len(job)+1 {
				v.add(Error, file, e.ID, fmt.Sprintf("id must be \"%s:<source-key>\"", job))
			}
			v.event(file, e, seen)
		}
	}
	for _, e := range cur.Manual {
		if e.JobID != model.ManualJobID {
			v.add(Error, "manual.json", e.ID, fmt.Sprintf("manual events must have job_id %q", model.ManualJobID))
		}
		v.event("manual.json", e, seen)
	}

	for _, id := range sortedKeys(cur.Overrides) {
		v.override(id, cur.Overrides[id])
	}
	v.overridden(cur)

	for _, id := range sortedKeys(cur.Jobs) {
		v.job(id, cur.Jobs[id])
	}

	if prev != nil {
		v.history(cur, prev, now)
		v.drift(cur, prev)
	}
	return Report{Issues: v.issues}
}

type validator struct{ issues []Issue }

func (v *validator) add(sev Severity, file, id, msg string) {
	v.issues = append(v.issues, Issue{Severity: sev, File: file, EventID: id, Msg: msg})
}

// event checks one event. seen tracks IDs for the duplicate check; pass nil to
// skip it (used for events as they look after overrides).
func (v *validator) event(file string, e model.Event, seen map[string]bool) {
	if seen != nil {
		if e.ID == "" {
			v.add(Error, file, "", "event with empty id")
		} else if seen[e.ID] {
			v.add(Error, file, e.ID, "duplicate id")
		}
		seen[e.ID] = true
	}

	if strings.TrimSpace(e.Title) == "" {
		v.add(Error, file, e.ID, "title is empty")
	}
	if e.TZ != nil {
		if _, err := time.LoadLocation(*e.TZ); err != nil || *e.TZ == "" {
			v.add(Error, file, e.ID, fmt.Sprintf("unknown tz %q", *e.TZ))
		}
	}
	if start, end, err := e.Bounds(); err != nil {
		if e.TZ == nil || validTZ(*e.TZ) {
			v.add(Error, file, e.ID, err.Error())
		}
	} else if !end.After(start) {
		msg := "end must be after start"
		if e.AllDay {
			msg += " (end is exclusive: a one-day event ends the next day)"
		}
		v.add(Error, file, e.ID, msg)
	}
	if e.RRule != nil {
		if e.TZ == nil {
			v.add(Error, file, e.ID, "a recurring event (rrule) needs tz")
		}
		if msg := rruleProblem(*e.RRule); msg != "" {
			v.add(Error, file, e.ID, fmt.Sprintf("invalid rrule %q: %s", *e.RRule, msg))
		} else if _, err := rrule.StrToROption(*e.RRule); err != nil {
			v.add(Error, file, e.ID, fmt.Sprintf("invalid rrule %q: %v", *e.RRule, err))
		}
	}

	over := false
	for _, m := range e.Reminders {
		if m < 0 {
			v.add(Error, file, e.ID, fmt.Sprintf("negative reminder %d", m))
		} else if m > maxReminderMinutes {
			over = true
		}
	}
	if over {
		v.add(Warning, file, e.ID, "reminder more than 4 weeks before start; the mirror drops it")
	}
	if len(e.Reminders) > maxReminders {
		v.add(Warning, file, e.ID, fmt.Sprintf("%d reminders; the mirror keeps the first %d", len(e.Reminders), maxReminders))
	}
}

// rruleProblem rejects rules that the rrule library accepts but Google Calendar
// rejects mid-sync: several lines, a DTSTART part, or a COUNT below 1.
func rruleProblem(rule string) string {
	if strings.ContainsAny(rule, "\r\n") {
		return "must be a single RRULE line"
	}
	for _, part := range strings.Split(strings.TrimPrefix(rule, "RRULE:"), ";") {
		key, val, _ := strings.Cut(strings.TrimSpace(part), "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "DTSTART") {
			return "must not contain DTSTART (the event's start is the first occurrence)"
		}
		if key == "COUNT" {
			if n, err := strconv.Atoi(val); err != nil || n < 1 {
				return "COUNT must be 1 or more"
			}
		}
	}
	return ""
}

// overridden checks Claude events as they look after their override is
// applied, so an override can't produce an event Google rejects mid-sync.
// Events that are already invalid on their own are reported once, not twice.
func (v *validator) overridden(cur *repo.Snapshot) {
	bad := map[string]bool{}
	for _, i := range v.issues {
		if i.Severity == Error && i.EventID != "" {
			bad[i.EventID] = true
		}
	}
	for _, it := range merge.View(cur) {
		if _, ok := cur.Overrides[it.ID]; !ok || it.JobID == model.ManualJobID || bad[it.ID] {
			continue
		}
		v.event("overrides.json", it.Event, nil)
	}
}

func (v *validator) job(id string, j model.Job) {
	file := "jobs/" + id + ".md"
	if j.ID != id {
		v.add(Error, file, "", fmt.Sprintf("id %q does not match the file name", j.ID))
	}
	switch j.Status {
	case model.StatusActive, model.StatusDone, model.StatusFailed:
	default:
		v.add(Error, file, "", fmt.Sprintf("status %q must be active, done or failed", j.Status))
	}
	switch j.Cadence {
	case model.CadenceDaily, model.CadenceWeekly, model.CadenceOnce:
	default:
		v.add(Error, file, "", fmt.Sprintf("cadence %q must be daily, weekly or once", j.Cadence))
	}
}

func validTZ(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && name != ""
}

func (v *validator) override(id string, o model.Override) {
	const file = "overrides.json"
	timing := 0
	for _, k := range sortedKeys(o) {
		if !slices.Contains(model.OverridableFields, k) {
			v.add(Error, file, id, fmt.Sprintf("override sets unknown field %q", k))
			continue
		}
		if slices.Contains(model.TimingFields, k) {
			timing++
		}
		var e model.Event
		if err := json.Unmarshal([]byte(`{"`+k+`":`+string(o[k])+`}`), &e); err != nil {
			v.add(Error, file, id, fmt.Sprintf("override field %q has a bad value: %v", k, err))
		}
	}
	if timing != 0 && timing != len(model.TimingFields) {
		v.add(Error, file, id, "override sets some but not all timing fields (start, end, all_day, rrule, tz)")
	}
}

// history reports past events that disappeared from a job that still exists.
func (v *validator) history(cur, prev *repo.Snapshot, now time.Time) {
	for _, job := range sortedKeys(prev.Events) {
		if _, ok := cur.Requests[job]; !ok {
			continue
		}
		have := map[string]bool{}
		for _, e := range cur.Events[job] {
			have[e.ID] = true
		}
		for _, e := range prev.Events[job] {
			start, _, err := e.Bounds()
			if err != nil || !start.Before(now) || have[e.ID] {
				continue
			}
			v.add(Error, "events/"+job+".json", e.ID, "past event was removed; history must be kept while the job exists")
		}
	}
}

// drift warns when an ID named in overrides or cancelled existed in the
// previous commit and is gone now, in a job that still exists.
func (v *validator) drift(cur, prev *repo.Snapshot) {
	existed := map[string]string{} // id → job
	for job, evs := range prev.Events {
		for _, e := range evs {
			existed[e.ID] = job
		}
	}
	for _, e := range prev.Manual {
		existed[e.ID] = model.ManualJobID
	}
	now := map[string]bool{}
	for _, evs := range cur.Events {
		for _, e := range evs {
			now[e.ID] = true
		}
	}
	for _, e := range cur.Manual {
		now[e.ID] = true
	}

	check := func(file, id string) {
		job, ok := existed[id]
		if !ok || now[id] {
			return
		}
		if _, live := cur.Requests[job]; job != model.ManualJobID && !live {
			return
		}
		v.add(Warning, file, id, "this ID existed in the previous commit and is gone; if the item still exists under a new ID, the cancel or edit no longer applies (possible ID drift)")
	}
	for _, id := range sortedKeys(cur.Overrides) {
		check("overrides.json", id)
	}
	for _, key := range cur.Cancelled {
		id, _ := merge.SplitKey(key)
		check("cancelled.json", id)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
