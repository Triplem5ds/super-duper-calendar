// Package gcal mirrors the merged view into the dedicated Google calendar over
// CalDAV, logged in with the owner's Gmail address and an app password.
package gcal

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"superduper/internal/merge"
)

// Google limits on reminders per event.
const (
	MaxReminders       = 5
	MaxReminderMinutes = 40320 // 4 weeks
)

// Event is one mirrored event: an iCalendar resource in the mirror calendar.
type Event struct {
	Href       string // server path of the resource; set by List
	UID        string // iCalendar UID, derived from the Super Duper ID
	Hash       string // X-SDC-HASH: hash of the mapped content; "" if missing
	Overridden bool   // the resource holds an occurrence edited in Google (RECURRENCE-ID)
	ICS        []byte // the body to PUT; set by ToICal
}

// dtstamp is fixed so that equal input gives an identical body. RFC 5545 only
// asks for a UTC timestamp; Google replaces it with its own.
const dtstamp = "20260101T000000Z"

// UID returns the iCalendar UID for a Super Duper event ID. Google stores each
// event at events/<UID>.ics, so the UID is kept to URL-safe characters.
func UID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "sdc-" + hex.EncodeToString(sum[:16]) + "@superduper"
}

// ToICal maps a merged item to an iCalendar event (spec "Google Calendar mirror
// → Mapping"). It returns warnings for clipped reminders.
func ToICal(it merge.Item) (Event, []string, error) {
	start, end, err := it.Bounds()
	if err != nil {
		return Event{}, nil, fmt.Errorf("event %s: %w", it.ID, err)
	}
	loc, err := it.Location()
	if err != nil {
		return Event{}, nil, fmt.Errorf("event %s: %w", it.ID, err)
	}

	uid := UID(it.ID)
	var b []string
	add := func(name, value string) { b = append(b, name+":"+value) }
	add("BEGIN", "VCALENDAR")
	add("VERSION", "2.0")
	add("PRODID", "-//Super Duper//syncer//EN")
	add("BEGIN", "VEVENT")
	add("UID", uid)
	add("DTSTAMP", dtstamp)

	const wall = "20060102T150405"
	switch {
	case it.AllDay:
		add("DTSTART;VALUE=DATE", strings.ReplaceAll(it.Start, "-", ""))
		add("DTEND;VALUE=DATE", strings.ReplaceAll(it.End, "-", ""))
	case it.TZ != nil || it.RRule != nil:
		// A zone keeps a recurrence on the same wall-clock time across DST.
		tz := ";TZID=" + loc.String()
		add("DTSTART"+tz, start.In(loc).Format(wall))
		add("DTEND"+tz, end.In(loc).Format(wall))
	default:
		add("DTSTART", start.UTC().Format(wall)+"Z")
		add("DTEND", end.UTC().Format(wall)+"Z")
	}

	if it.RRule != nil {
		add("RRULE", strings.TrimPrefix(*it.RRule, "RRULE:"))
		clock := start.In(loc).Format("150405")
		for _, d := range it.ExDates {
			day := strings.ReplaceAll(d, "-", "")
			if it.AllDay {
				add("EXDATE;VALUE=DATE", day)
			} else {
				add("EXDATE;TZID="+loc.String(), day+"T"+clock)
			}
		}
	}

	add("SUMMARY", escapeText(it.Title))
	if desc := joinNonEmpty("\n\n", it.URL, it.Notes); desc != "" {
		add("DESCRIPTION", escapeText(desc))
	}
	add("X-SDC-ID", escapeText(it.ID))

	var warns []string
	kept := 0
	for _, m := range it.Reminders {
		if m < 0 || m > MaxReminderMinutes {
			warns = append(warns, fmt.Sprintf("event %s: dropped reminder %d min (Google allows 0-%d)", it.ID, m, MaxReminderMinutes))
			continue
		}
		if kept == MaxReminders {
			warns = append(warns, fmt.Sprintf("event %s: dropped reminder %d min (Google allows %d per event)", it.ID, m, MaxReminders))
			continue
		}
		kept++
		add("BEGIN", "VALARM")
		add("ACTION", "DISPLAY")
		add("DESCRIPTION", "Reminder")
		add("TRIGGER", fmt.Sprintf("-PT%dM", m))
		add("END", "VALARM")
	}

	// The hash covers every line above; it goes in just before END:VEVENT.
	sum := sha256.Sum256([]byte(strings.Join(b, "\n")))
	hash := hex.EncodeToString(sum[:])
	add("X-SDC-HASH", hash)
	add("END", "VEVENT")
	add("END", "VCALENDAR")

	var out strings.Builder
	for _, l := range b {
		out.WriteString(fold(l))
	}
	return Event{UID: uid, Hash: hash, ICS: []byte(out.String())}, warns, nil
}

// escapeText escapes an iCalendar TEXT value (RFC 5545 §3.3.11).
func escapeText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

// fold splits a content line into lines of at most 75 octets, never inside a
// UTF-8 character, and ends each with CRLF (RFC 5545 §3.1).
func fold(line string) string {
	var out strings.Builder
	limit := 75
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		out.WriteString(line[:cut])
		out.WriteString("\r\n ")
		line = line[cut:]
		limit = 74 // continuation lines start with a space
	}
	out.WriteString(line)
	out.WriteString("\r\n")
	return out.String()
}

// parseICal reads what the reconciler needs from a stored resource: the UID,
// the X-SDC-HASH of the main event, and whether Google added an edited
// occurrence (a VEVENT with RECURRENCE-ID). Alarms and time zones are skipped.
func parseICal(body string) (uid, hash string, overridden bool) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\n ", "")
	body = strings.ReplaceAll(body, "\n\t", "")
	depth := 0 // nesting inside a VEVENT; 1 = the VEVENT itself
	var curUID, curHash string
	var curOverride bool
	for _, l := range strings.Split(body, "\n") {
		name, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		if i := strings.IndexByte(name, ';'); i >= 0 {
			name = name[:i]
		}
		name = strings.ToUpper(name)
		switch {
		case name == "BEGIN" && value == "VEVENT":
			depth, curUID, curHash, curOverride = 1, "", "", false
		case depth == 0:
		case name == "BEGIN":
			depth++
		case name == "END":
			depth--
			if depth == 0 {
				if uid == "" {
					uid = curUID
				}
				if curOverride {
					overridden = true
				} else if hash == "" {
					hash, uid = curHash, curUID
				}
			}
		case depth != 1:
		case name == "UID":
			curUID = value
		case name == "X-SDC-HASH":
			curHash = value
		case name == "RECURRENCE-ID":
			curOverride = true
		}
	}
	return uid, hash, overridden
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
