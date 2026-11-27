// Package gcal mirrors the merged view into the dedicated Google calendar.
package gcal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/api/calendar/v3"

	"superduper/internal/merge"
)

// Private extended properties on every mirrored event.
const (
	PropID   = "sdc_id"   // Super Duper event ID
	PropHash = "sdc_hash" // hash of the mapped content, to skip unchanged events
)

// Google limits on reminder overrides.
const (
	MaxReminders       = 5
	MaxReminderMinutes = 40320 // 4 weeks
)

// ToGoogle maps a merged item to a Google event (spec "Google Calendar mirror →
// Mapping"). It returns warnings for clipped reminders.
func ToGoogle(it merge.Item) (*calendar.Event, []string, error) {
	start, _, err := it.Bounds()
	if err != nil {
		return nil, nil, fmt.Errorf("event %s: %w", it.ID, err)
	}
	loc, err := it.Location()
	if err != nil {
		return nil, nil, fmt.Errorf("event %s: %w", it.ID, err)
	}

	g := &calendar.Event{
		Summary:     it.Title,
		Description: joinNonEmpty("\n\n", it.URL, it.Notes),
		Start:       &calendar.EventDateTime{},
		End:         &calendar.EventDateTime{},
	}
	if it.AllDay {
		g.Start.Date, g.End.Date = it.Start, it.End
	} else {
		g.Start.DateTime, g.End.DateTime = it.Start, it.End
	}
	if it.TZ != nil {
		g.Start.TimeZone, g.End.TimeZone = *it.TZ, *it.TZ
	}

	if it.RRule != nil {
		g.Recurrence = []string{"RRULE:" + strings.TrimPrefix(*it.RRule, "RRULE:")}
		wall := start.In(loc).Format("150405")
		for _, d := range it.ExDates {
			day := strings.ReplaceAll(d, "-", "")
			if it.AllDay {
				g.Recurrence = append(g.Recurrence, "EXDATE;VALUE=DATE:"+day)
			} else {
				g.Recurrence = append(g.Recurrence, fmt.Sprintf("EXDATE;TZID=%s:%sT%s", loc.String(), day, wall))
			}
		}
	}

	var warns []string
	g.Reminders = &calendar.EventReminders{UseDefault: false, ForceSendFields: []string{"UseDefault"}}
	for _, m := range it.Reminders {
		if m < 0 || m > MaxReminderMinutes {
			warns = append(warns, fmt.Sprintf("event %s: dropped reminder %d min (Google allows 0-%d)", it.ID, m, MaxReminderMinutes))
			continue
		}
		if len(g.Reminders.Overrides) == MaxReminders {
			warns = append(warns, fmt.Sprintf("event %s: dropped reminder %d min (Google allows %d per event)", it.ID, m, MaxReminders))
			continue
		}
		g.Reminders.Overrides = append(g.Reminders.Overrides, &calendar.EventReminder{
			Method: "popup", Minutes: int64(m), ForceSendFields: []string{"Minutes"},
		})
	}

	b, err := json.Marshal(g)
	if err != nil {
		return nil, nil, fmt.Errorf("event %s: %w", it.ID, err)
	}
	sum := sha256.Sum256(b)
	g.ExtendedProperties = &calendar.EventExtendedProperties{Private: map[string]string{
		PropID:   it.ID,
		PropHash: hex.EncodeToString(sum[:]),
	}}
	return g, warns, nil
}

func joinNonEmpty(sep string, parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, sep)
}
