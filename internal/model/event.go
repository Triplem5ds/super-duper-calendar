// Package model holds the data types stored in the data repo.
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// ManualJobID is the job_id of events the owner adds by hand.
const ManualJobID = "manual"

// DefaultTZ is used for all-day events and recurrences without an explicit tz.
const DefaultTZ = "Africa/Cairo"

// TimingFields are overridden together as one unit (spec "Merge").
var TimingFields = []string{"start", "end", "all_day", "rrule", "tz"}

// OverridableFields are the event fields an override may set.
var OverridableFields = []string{"title", "start", "end", "all_day", "rrule", "tz", "reminders", "url", "notes"}

// Event is one entry in events/<job-id>.json or manual.json.
type Event struct {
	ID        string  `json:"id"`
	JobID     string  `json:"job_id"`
	Title     string  `json:"title"`
	Start     string  `json:"start"`
	End       string  `json:"end"`
	AllDay    bool    `json:"all_day"`
	RRule     *string `json:"rrule"`
	TZ        *string `json:"tz"`
	Reminders []int   `json:"reminders"`
	URL       string  `json:"url"`
	Notes     string  `json:"notes"`
}

// Override is one entry of overrides.json: field name → replacement JSON value.
type Override map[string]json.RawMessage

// Location returns the event's time zone, DefaultTZ when TZ is nil.
func (e Event) Location() (*time.Location, error) {
	name := DefaultTZ
	if e.TZ != nil {
		name = *e.TZ
	}
	return time.LoadLocation(name)
}

// Bounds parses Start and End. All-day events are dates at 00:00 in the event's
// time zone; timed events are RFC 3339 with an offset.
func (e Event) Bounds() (start, end time.Time, err error) {
	if e.AllDay {
		loc, err := e.Location()
		if err != nil {
			return start, end, err
		}
		if start, err = time.ParseInLocation(time.DateOnly, e.Start, loc); err != nil {
			return start, end, fmt.Errorf("start: %w", err)
		}
		if end, err = time.ParseInLocation(time.DateOnly, e.End, loc); err != nil {
			return start, end, fmt.Errorf("end: %w", err)
		}
		return start, end, nil
	}
	if start, err = time.Parse(time.RFC3339, e.Start); err != nil {
		return start, end, fmt.Errorf("start: %w", err)
	}
	if end, err = time.Parse(time.RFC3339, e.End); err != nil {
		return start, end, fmt.Errorf("end: %w", err)
	}
	return start, end, nil
}
