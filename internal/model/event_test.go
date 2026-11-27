package model

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBoundsTimed(t *testing.T) {
	e := Event{Start: "2026-11-29T16:35:00+02:00", End: "2026-11-29T18:35:00+02:00"}
	start, end, err := e.Bounds()
	if err != nil {
		t.Fatal(err)
	}
	if got := end.Sub(start); got != 2*time.Hour {
		t.Errorf("duration = %v, want 2h", got)
	}
	want := time.Date(2026, 11, 29, 14, 35, 0, 0, time.UTC)
	if !start.UTC().Equal(want) {
		t.Errorf("start UTC = %v, want %v", start.UTC(), want)
	}
}

func TestBoundsAllDayUsesTZ(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	e := Event{AllDay: true, Start: "2026-12-25", End: "2026-12-26"}
	start, end, err := e.Bounds()
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 25, 0, 0, 0, 0, cairo); !start.Equal(want) {
		t.Errorf("start = %v, want %v", start, want)
	}
	if want := time.Date(2026, 12, 26, 0, 0, 0, 0, cairo); !end.Equal(want) {
		t.Errorf("end = %v, want %v", end, want)
	}
}

func TestBoundsRejectsMissingOffset(t *testing.T) {
	e := Event{Start: "2026-11-29T16:35:00", End: "2026-11-29T18:35:00+02:00"}
	if _, _, err := e.Bounds(); err == nil {
		t.Fatal("expected error for start without offset")
	}
}

func TestEventJSONRoundTripKeepsNulls(t *testing.T) {
	b, err := json.Marshal(Event{ID: "x:1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"rrule":null`) {
		t.Errorf("json = %s, want it to contain \"rrule\":null", b)
	}
}
