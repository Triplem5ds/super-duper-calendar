package model

import (
	"strings"
	"testing"
	"time"
)

const gtaJob = `---
id: gta6-release-k3f9
status: active            # active | done | failed
cadence: weekly           # daily | weekly | once
request_hash: 9c1e
last_run: 2026-11-27T06:00:00+02:00
last_error: null
assumptions:
  - "Only official Rockstar announcements count as a release date."
---
## Interpretation
Look for: a confirmed GTA 6 release date.
`

func TestParseJob(t *testing.T) {
	j, err := ParseJob([]byte(gtaJob))
	if err != nil {
		t.Fatal(err)
	}
	if j.ID != "gta6-release-k3f9" || j.Status != StatusActive || j.Cadence != CadenceWeekly {
		t.Errorf("got id=%q status=%q cadence=%q", j.ID, j.Status, j.Cadence)
	}
	want := time.Date(2026, 11, 27, 6, 0, 0, 0, time.FixedZone("", 2*3600))
	if j.LastRun == nil || !j.LastRun.Equal(want) {
		t.Errorf("last_run = %v, want %v", j.LastRun, want)
	}
	if j.LastError != nil {
		t.Errorf("last_error = %v, want nil", *j.LastError)
	}
	if len(j.Assumptions) != 1 {
		t.Errorf("assumptions = %v, want 1 entry", j.Assumptions)
	}
	if !strings.HasPrefix(j.Interpretation, "## Interpretation") {
		t.Errorf("interpretation = %q", j.Interpretation)
	}
}

func TestParseJobWithoutFrontMatter(t *testing.T) {
	if _, err := ParseJob([]byte("## Interpretation\nsomething\n")); err == nil {
		t.Fatal("expected error for missing front matter")
	}
}
