package repo

import (
	"strings"
	"testing"
	"testing/fstest"
)

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func TestLoadEmptyRepo(t *testing.T) {
	s, err := Load(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != "" {
		t.Errorf("SchemaVersion = %q, want empty", s.SchemaVersion)
	}
	if s.Requests == nil || s.Jobs == nil || s.Events == nil || s.Overrides == nil {
		t.Fatal("maps must be non-nil")
	}
	if len(s.Requests)+len(s.Jobs)+len(s.Events)+len(s.Manual)+len(s.Overrides)+len(s.Cancelled)+len(s.FileErrors) != 0 {
		t.Errorf("expected empty snapshot, got %+v", s)
	}
}

func TestLoadFullRepo(t *testing.T) {
	fsys := fstest.MapFS{
		"schema_version":              file("1\n"),
		"requests/codeforces-x7q2.md": file("Upcoming contests\n"),
		"jobs/codeforces-x7q2.md":     file("---\nid: codeforces-x7q2\nstatus: active\ncadence: daily\n---\n## Interpretation\n"),
		"events/codeforces-x7q2.json": file(`[
			{"id":"codeforces-x7q2:2087","job_id":"codeforces-x7q2","title":"A","start":"2026-11-29T16:35:00+02:00","end":"2026-11-29T18:35:00+02:00"},
			{"id":"codeforces-x7q2:2088","job_id":"codeforces-x7q2","title":"B","start":"2026-11-30T16:35:00+02:00","end":"2026-11-30T18:35:00+02:00"}]`),
		"manual.json":    file(`[{"id":"m1","job_id":"manual","title":"M","start":"2026-12-01T10:00:00+02:00","end":"2026-12-01T11:00:00+02:00"}]`),
		"overrides.json": file(`{"codeforces-x7q2:2087":{"reminders":[60]}}`),
		"cancelled.json": file(`["codeforces-x7q2:2088"]`),
	}
	s, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != "1" {
		t.Errorf("SchemaVersion = %q", s.SchemaVersion)
	}
	if len(s.Requests) != 1 || len(s.Jobs) != 1 || len(s.Events["codeforces-x7q2"]) != 2 ||
		len(s.Manual) != 1 || len(s.Overrides) != 1 || len(s.Cancelled) != 1 {
		t.Errorf("unexpected counts: %+v", s)
	}
	if got := s.Events["codeforces-x7q2"][1].ID; got != "codeforces-x7q2:2088" {
		t.Errorf("second event ID = %q", got)
	}
	if s.Jobs["codeforces-x7q2"].Cadence != "daily" {
		t.Errorf("job cadence = %q", s.Jobs["codeforces-x7q2"].Cadence)
	}
	if len(s.FileErrors) != 0 {
		t.Errorf("FileErrors = %v", s.FileErrors)
	}
}

func TestLoadRecordsParseErrors(t *testing.T) {
	s, err := Load(fstest.MapFS{"manual.json": file(`[{"id": "a",}]`)})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.FileErrors) != 1 || s.FileErrors[0].Path != "manual.json" {
		t.Fatalf("FileErrors = %+v, want one for manual.json", s.FileErrors)
	}
	if len(s.Manual) != 0 {
		t.Errorf("Manual = %v, want empty", s.Manual)
	}
}

func TestLoadIgnoresUnrelatedFiles(t *testing.T) {
	s, err := Load(fstest.MapFS{
		"README.md":        file("# data"),
		"events/notes.txt": file("not json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Events) != 0 || len(s.FileErrors) != 0 {
		t.Errorf("Events=%v FileErrors=%v, want none", s.Events, s.FileErrors)
	}
}

func TestLoadRejectsUnknownEventFields(t *testing.T) {
	s, err := Load(fstest.MapFS{
		"manual.json":     file(`[{"id":"m1","job_id":"manual","title":"M","start":"2026-12-01T10:00:00+02:00","end":"2026-12-01T11:00:00+02:00","reminder":[5]}]`),
		"events/j-1.json": file(`[{"id":"j-1:a","job_id":"j-1","title":"A","start":"2026-12-01T10:00:00+02:00","end":"2026-12-01T11:00:00+02:00","rule":"FREQ=DAILY"}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.FileErrors) != 2 {
		t.Fatalf("FileErrors = %v, want 2 (a typo'd field must not be silently ignored)", s.FileErrors)
	}
	for _, fe := range s.FileErrors {
		if !strings.Contains(fe.Err.Error(), "unknown field") {
			t.Errorf("%s: %v, want an unknown-field error", fe.Path, fe.Err)
		}
	}
}
