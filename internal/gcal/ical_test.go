package gcal

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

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

// lines returns the unfolded content lines of an iCalendar body.
func lines(body []byte) []string {
	s := strings.ReplaceAll(string(body), "\r\n ", "")
	return strings.Split(strings.TrimSuffix(s, "\r\n"), "\r\n")
}

func has(t *testing.T, body []byte, want ...string) {
	t.Helper()
	got := lines(body)
	for _, w := range want {
		found := false
		for _, l := range got {
			if l == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing line %q in:\n%s", w, body)
		}
	}
}

func hasNot(t *testing.T, body []byte, prefix string) {
	t.Helper()
	for _, l := range lines(body) {
		if strings.HasPrefix(l, prefix) {
			t.Errorf("unexpected line %q", l)
		}
	}
}

func TestToICalTimed(t *testing.T) {
	ev, warns, err := ToICal(specEvent())
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings = %v", warns)
	}
	has(t, ev.ICS,
		"BEGIN:VCALENDAR", "VERSION:2.0", "BEGIN:VEVENT", "END:VEVENT", "END:VCALENDAR",
		"UID:"+ev.UID,
		"DTSTART:20261129T143500Z", "DTEND:20261129T163500Z", // no tz, not recurring: UTC
		`SUMMARY:Codeforces Round 1012 (Div. 2)`,
		`DESCRIPTION:https://codeforces.com/contest/2087`,
		"X-SDC-ID:codeforces-x7q2:2087",
		"X-SDC-HASH:"+ev.Hash,
		"BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT30M", "END:VALARM",
	)
	if !regexp.MustCompile(`^sdc-[0-9a-f]{32}@superduper$`).MatchString(ev.UID) {
		t.Errorf("UID = %q", ev.UID)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(ev.Hash) {
		t.Errorf("Hash = %q", ev.Hash)
	}
	if !strings.HasSuffix(string(ev.ICS), "END:VCALENDAR\r\n") {
		t.Error("body must end with CRLF")
	}
}

func TestToICalUIDIsStablePerID(t *testing.T) {
	a, _, _ := ToICal(specEvent())
	it := specEvent()
	it.Title = "Renamed"
	b, _, _ := ToICal(it)
	if a.UID != b.UID {
		t.Errorf("UID changed with the title: %q vs %q", a.UID, b.UID)
	}
	if a.UID == UID("other") {
		t.Error("different IDs share a UID")
	}
}

func TestToICalDescriptionJoinsURLAndNotesAndEscapes(t *testing.T) {
	it := specEvent()
	it.Title = `A, B; C\D`
	it.Notes = "Div. 2 only\nbring water"
	ev, _, _ := ToICal(it)
	has(t, ev.ICS,
		`SUMMARY:A\, B\; C\\D`,
		`DESCRIPTION:https://codeforces.com/contest/2087\n\nDiv. 2 only\nbring water`)
}

func TestToICalNoDescriptionWhenEmpty(t *testing.T) {
	it := specEvent()
	it.URL, it.Reminders = "", nil // alarms carry their own DESCRIPTION
	ev, _, _ := ToICal(it)
	hasNot(t, ev.ICS, "DESCRIPTION:")
}

func TestToICalAllDay(t *testing.T) {
	it := merge.Item{Event: model.Event{ID: "m1", JobID: model.ManualJobID, Title: "Xmas",
		AllDay: true, Start: "2026-12-25", End: "2026-12-26"}}
	ev, _, err := ToICal(it)
	if err != nil {
		t.Fatal(err)
	}
	has(t, ev.ICS, "DTSTART;VALUE=DATE:20261225", "DTEND;VALUE=DATE:20261226")
	hasNot(t, ev.ICS, "BEGIN:VALARM")
}

func TestToICalRecurringUsesWallClockInTZ(t *testing.T) {
	ev, _, err := ToICal(gold())
	if err != nil {
		t.Fatal(err)
	}
	has(t, ev.ICS,
		"DTSTART;TZID=Africa/Cairo:20260401T095000",
		"DTEND;TZID=Africa/Cairo:20260401T100000",
		"RRULE:FREQ=DAILY",
		"TRIGGER:-PT0M")
}

func TestToICalRecurringWithoutTZUsesDefaultTZ(t *testing.T) {
	it := gold()
	it.TZ = nil
	ev, _, _ := ToICal(it)
	has(t, ev.ICS, "DTSTART;TZID="+model.DefaultTZ+":20260401T095000")
}

func TestToICalRRulePrefixNotDoubled(t *testing.T) {
	it := gold()
	it.RRule = str("RRULE:FREQ=WEEKLY")
	ev, _, _ := ToICal(it)
	has(t, ev.ICS, "RRULE:FREQ=WEEKLY")
}

func TestToICalExDateUsesWallClockInTZ(t *testing.T) {
	it := gold()
	it.ExDates = []string{"2026-07-10"} // summer: Cairo is on DST
	ev, _, _ := ToICal(it)
	has(t, ev.ICS, "EXDATE;TZID=Africa/Cairo:20260710T095000")
}

func TestToICalExDateAllDay(t *testing.T) {
	it := merge.Item{Event: model.Event{ID: "m1", JobID: model.ManualJobID, Title: "Weekly",
		AllDay: true, Start: "2026-12-04", End: "2026-12-05", RRule: str("FREQ=WEEKLY"), TZ: str("Africa/Cairo")},
		ExDates: []string{"2026-12-25"}}
	ev, _, _ := ToICal(it)
	has(t, ev.ICS, "EXDATE;VALUE=DATE:20261225")
}

func TestToICalClipsReminders(t *testing.T) {
	it := specEvent()
	it.Reminders = []int{0, 5, 10, 15, 20, 25, 50000}
	ev, warns, err := ToICal(it)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines(ev.ICS) {
		if strings.HasPrefix(l, "TRIGGER:") {
			got = append(got, l)
		}
	}
	want := "TRIGGER:-PT0M TRIGGER:-PT5M TRIGGER:-PT10M TRIGGER:-PT15M TRIGGER:-PT20M"
	if strings.Join(got, " ") != want {
		t.Errorf("triggers = %v, want %s", got, want)
	}
	if len(warns) != 2 {
		t.Errorf("warnings = %v, want 2", warns)
	}
}

func TestToICalHashChangesWithContent(t *testing.T) {
	a, _, _ := ToICal(specEvent())
	b, _, _ := ToICal(specEvent())
	if a.Hash != b.Hash || string(a.ICS) != string(b.ICS) {
		t.Error("identical input gave different output")
	}
	it := specEvent()
	it.Title = "Renamed"
	c, _, _ := ToICal(it)
	if a.Hash == c.Hash {
		t.Error("different title gave the same hash")
	}
}

func TestToICalFoldsLongLines(t *testing.T) {
	it := specEvent()
	it.Notes = strings.Repeat("é", 100) // 2 bytes each: must not split a character
	ev, _, _ := ToICal(it)
	for _, l := range strings.Split(string(ev.ICS), "\r\n") {
		if len(l) > 75 {
			t.Errorf("line of %d octets: %q", len(l), l)
		}
		if !utf8.ValidString(l) {
			t.Errorf("fold split a character: %q", l)
		}
	}
	has(t, ev.ICS, "DESCRIPTION:https://codeforces.com/contest/2087\\n\\n"+strings.Repeat("é", 100))
}

func TestToICalRejectsBadTimes(t *testing.T) {
	it := specEvent()
	it.Start = "nope"
	if _, _, err := ToICal(it); err == nil {
		t.Error("want error for unparseable start")
	}
}

func TestParseICalMasterAndOverride(t *testing.T) {
	body := "BEGIN:VCALENDAR\r\nBEGIN:VTIMEZONE\r\nTZID:Africa/Cairo\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nUID:sdc-abc@superduper\r\nRRULE:FREQ=DAILY\r\nX-SDC-HASH:12\r\n 34\r\n" +
		"BEGIN:VALARM\r\nUID:alarm-uid\r\nTRIGGER:-PT5M\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:sdc-abc@superduper\r\nRECURRENCE-ID;TZID=Africa/Cairo:20261202T095000\r\nSUMMARY:moved\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	uid, hash, overridden := parseICal(body)
	if uid != "sdc-abc@superduper" || hash != "1234" || !overridden {
		t.Errorf("parseICal = %q %q %v", uid, hash, overridden)
	}
}

func TestParseICalPlainLFAndNoHash(t *testing.T) {
	body := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:hand-made\nSUMMARY:added on the phone\nEND:VEVENT\nEND:VCALENDAR\n"
	uid, hash, overridden := parseICal(body)
	if uid != "hand-made" || hash != "" || overridden {
		t.Errorf("parseICal = %q %q %v", uid, hash, overridden)
	}
}
