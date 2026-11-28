package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"superduper/internal/gcal"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// fakeAPI is a minimal in-memory gcal.API (the gcal package's own fake lives in
// an internal test file this package can't import).
type fakeAPI struct {
	events  []gcal.Event
	inserts int
	summary string
}

func (f *fakeAPI) Summary(context.Context, string) (string, error) {
	if f.summary == "" {
		return gcal.MirrorCalendarName, nil
	}
	return f.summary, nil
}
func (f *fakeAPI) List(context.Context, string) ([]gcal.Event, error) { return f.events, nil }
func (f *fakeAPI) Put(_ context.Context, _ string, ev gcal.Event) error {
	f.inserts++
	f.events = append(f.events, ev)
	return nil
}
func (f *fakeAPI) Delete(context.Context, string, string) error { return nil }

var fullEnv = map[string]string{
	"GOOGLE_EMAIL": "owner@gmail.com", "GOOGLE_APP_PASSWORD": "app-pass",
	"MIRROR_CALENDAR_ID": "abc@group.calendar.google.com",
}

type result struct {
	code           int
	stdout, stderr string
	apiCalled      bool
	api            *fakeAPI
}

func runWith(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	r := result{api: &fakeAPI{}}
	newAPI := func(context.Context) (gcal.API, error) {
		r.apiCalled = true
		return r.api, nil
	}
	r.code = run(context.Background(), args, func(k string) string { return env[k] }, newAPI, &out, &errb, now)
	r.stdout, r.stderr = out.String(), errb.String()
	return r
}

func TestValidateCommandValid(t *testing.T) {
	r := runWith(t, nil, "validate", "-data", "testdata/valid")
	if r.code != 0 {
		t.Fatalf("exit %d, stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
}

func TestValidateCommandMalformed(t *testing.T) {
	r := runWith(t, nil, "validate", "-data", "testdata/malformed")
	if r.code != 1 || !strings.Contains(r.stdout, "manual.json") {
		t.Fatalf("exit %d, stdout=%q", r.code, r.stdout)
	}
}

func TestSyncMalformedFileWritesNothing(t *testing.T) {
	r := runWith(t, fullEnv, "sync", "-data", "testdata/malformed")
	if r.code != 1 {
		t.Errorf("exit %d, want 1", r.code)
	}
	if !strings.Contains(r.stdout, "manual.json") {
		t.Errorf("stdout %q should name manual.json", r.stdout)
	}
	if r.apiCalled {
		t.Error("Google API was used despite validation errors")
	}
}

func TestSyncInsertsView(t *testing.T) {
	r := runWith(t, fullEnv, "sync", "-data", "testdata/valid")
	if r.code != 0 {
		t.Fatalf("exit %d, stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
	if r.api.inserts != 3 { // two contests + the manual recurring event
		t.Errorf("inserts = %d, want 3", r.api.inserts)
	}
	if !strings.Contains(r.stdout, "inserted=3") {
		t.Errorf("stdout = %q", r.stdout)
	}
}

func TestSyncWithPrevDir(t *testing.T) {
	r := runWith(t, fullEnv, "sync", "-data", "testdata/valid", "-prev", "testdata/valid")
	if r.code != 0 {
		t.Fatalf("exit %d, stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
}

func TestSyncMissingEnvIsUsageError(t *testing.T) {
	env := map[string]string{}
	for k, v := range fullEnv {
		env[k] = v
	}
	delete(env, "MIRROR_CALENDAR_ID")
	r := runWith(t, env, "sync", "-data", "testdata/valid")
	if r.code != 2 || !strings.Contains(r.stderr, "MIRROR_CALENDAR_ID") {
		t.Errorf("exit %d, stderr=%q", r.code, r.stderr)
	}
	if r.apiCalled {
		t.Error("Google API was used without configuration")
	}
}

func TestStaleCommand(t *testing.T) {
	r := runWith(t, nil, "stale", "-data", "testdata/stale")
	if r.code != 1 || !strings.Contains(r.stdout, "cf-x7q2") {
		t.Errorf("exit %d, stdout=%q", r.code, r.stdout)
	}
	if r := runWith(t, nil, "stale", "-data", "testdata/valid"); r.code != 0 {
		t.Errorf("fresh repo: exit %d, stdout=%q", r.code, r.stdout)
	}
}

func TestUnknownCommand(t *testing.T) {
	if r := runWith(t, nil, "frobnicate"); r.code != 2 {
		t.Errorf("exit %d, want 2", r.code)
	}
	if r := runWith(t, nil); r.code != 2 {
		t.Errorf("no args: exit %d, want 2", r.code)
	}
}

func TestSetupIsGone(t *testing.T) {
	// The OAuth setup command was removed with the move to CalDAV app passwords.
	if r := runWith(t, nil, "setup"); r.code != 2 || !strings.Contains(r.stderr, "unknown command") {
		t.Errorf("exit %d, stderr=%q", r.code, r.stderr)
	}
}

func TestSyncNeedsAppPassword(t *testing.T) {
	env := map[string]string{}
	for k, v := range fullEnv {
		env[k] = v
	}
	delete(env, "GOOGLE_APP_PASSWORD")
	r := runWith(t, env, "sync", "-data", "testdata/valid")
	if r.code != 2 || !strings.Contains(r.stderr, "GOOGLE_APP_PASSWORD") || r.apiCalled {
		t.Errorf("exit %d, stderr=%q, apiCalled=%v", r.code, r.stderr, r.apiCalled)
	}
}

func TestVersionCommand(t *testing.T) {
	r := runWith(t, nil, "version")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "dev" {
		t.Errorf("exit %d, stdout=%q", r.code, r.stdout)
	}
}

func TestSyncRefusesNonMirrorCalendar(t *testing.T) {
	env := map[string]string{}
	for k, v := range fullEnv {
		env[k] = v
	}
	env["MIRROR_CALENDAR_ID"] = "primary"
	r := runWith(t, env, "sync", "-data", "testdata/valid")
	if r.code != 1 || r.api.inserts != 0 {
		t.Errorf("exit %d, inserts %d: must refuse to touch the primary calendar", r.code, r.api.inserts)
	}
}
