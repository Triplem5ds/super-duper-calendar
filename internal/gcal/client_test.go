package gcal

import (
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"google.golang.org/api/googleapi"
)

func TestWithRetryRetriesRateLimit(t *testing.T) {
	calls := 0
	var slept []time.Duration
	err := withRetry(func() error {
		calls++
		if calls <= 2 {
			return &googleapi.Error{Code: 403, Errors: []googleapi.ErrorItem{{Reason: "rateLimitExceeded"}}}
		}
		return nil
	}, func(d time.Duration) { slept = append(slept, d) })
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Errorf("calls = %d, want 3", calls)
	}
	if !reflect.DeepEqual(slept, []time.Duration{time.Second, 2 * time.Second}) {
		t.Errorf("slept = %v, want [1s 2s]", slept)
	}
}

func TestWithRetryGivesUpAfterSeven(t *testing.T) {
	calls := 0
	err := withRetry(func() error {
		calls++
		return &googleapi.Error{Code: 429}
	}, func(time.Duration) {})
	if err == nil {
		t.Fatal("want error after 7 attempts")
	}
	if calls != 7 { // waits 1+2+4+8+16+32 = 63s, enough for a per-minute quota to reset
		t.Errorf("calls = %d, want 7", calls)
	}
}

func TestWithRetryDoesNotRetryOtherErrors(t *testing.T) {
	calls := 0
	_ = withRetry(func() error {
		calls++
		return &googleapi.Error{Code: 404}
	}, func(time.Duration) {})
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	calls = 0
	_ = withRetry(func() error {
		calls++
		return &googleapi.Error{Code: 403, Errors: []googleapi.ErrorItem{{Reason: "forbidden"}}}
	}, func(time.Duration) {})
	if calls != 1 {
		t.Errorf("plain 403: calls = %d, want 1", calls)
	}
	calls = 0
	_ = withRetry(func() error { calls++; return errors.New("network") }, func(time.Duration) {})
	if calls != 1 {
		t.Errorf("non-API error: calls = %d, want 1", calls)
	}
}

func TestIsGone(t *testing.T) {
	if !isGone(&googleapi.Error{Code: 404}) || !isGone(&googleapi.Error{Code: 410}) {
		t.Error("404 and 410 must count as already deleted")
	}
	if isGone(&googleapi.Error{Code: 500}) || isGone(nil) {
		t.Error("500 and nil are not gone")
	}
}

func TestWithRetryHonoursRetryAfter(t *testing.T) {
	calls := 0
	var slept []time.Duration
	_ = withRetry(func() error {
		calls++
		if calls == 1 {
			return &googleapi.Error{Code: 429, Header: http.Header{"Retry-After": []string{"20"}}}
		}
		return nil
	}, func(d time.Duration) { slept = append(slept, d) })
	if !reflect.DeepEqual(slept, []time.Duration{20 * time.Second}) {
		t.Errorf("slept = %v, want [20s]", slept)
	}
}

func TestWithRetryCapsRetryAfter(t *testing.T) {
	var slept []time.Duration
	calls := 0
	_ = withRetry(func() error {
		calls++
		if calls == 1 {
			return &googleapi.Error{Code: 429, Header: http.Header{"Retry-After": []string{"3600"}}}
		}
		return nil
	}, func(d time.Duration) { slept = append(slept, d) })
	if !reflect.DeepEqual(slept, []time.Duration{64 * time.Second}) {
		t.Errorf("slept = %v, want [64s]", slept)
	}
}
