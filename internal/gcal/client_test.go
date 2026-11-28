package gcal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testCal = "abc@group.calendar.google.com"

// davServer is a fake Google CalDAV endpoint. It checks the login and records
// every request as "METHOD path".
type davServer struct {
	t       *testing.T
	reqs    []string
	bodies  map[string]string // PUT path → body
	status  map[string]int    // "METHOD path" → status to answer instead
	headers map[string]string // "METHOD path" → Retry-After to send
	report  string
}

func newDAV(t *testing.T) (*davServer, *client) {
	d := &davServer{t: t, bodies: map[string]string{}, status: map[string]int{}, headers: map[string]string{}}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	c := newClient(srv.URL+"/calendar/dav/", "owner@gmail.com", "app-pass", srv.Client())
	c.sleep = func(time.Duration) {}
	return d, c
}

func (d *davServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.EscapedPath()
	d.reqs = append(d.reqs, key)
	if u, p, ok := r.BasicAuth(); !ok || u != "owner@gmail.com" || p != "app-pass" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if ra, ok := d.headers[key]; ok {
		w.Header().Set("Retry-After", ra)
	}
	if code, ok := d.status[key]; ok {
		w.WriteHeader(code)
		return
	}
	body, _ := io.ReadAll(r.Body)
	switch r.Method {
	case "PROPFIND":
		if r.Header.Get("Depth") != "0" {
			d.t.Errorf("PROPFIND Depth = %q, want 0", r.Header.Get("Depth"))
		}
		w.WriteHeader(207)
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><D:multistatus xmlns:D="DAV:"><D:response>`+
			`<D:href>`+r.URL.Path+`</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status>`+
			`<D:prop><D:displayname>Super Duper</D:displayname></D:prop></D:propstat></D:response></D:multistatus>`)
	case "REPORT":
		if !strings.Contains(string(body), "calendar-data") {
			d.t.Errorf("REPORT does not ask for calendar-data: %s", body)
		}
		w.WriteHeader(207)
		io.WriteString(w, d.report)
	case "PUT":
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/calendar") {
			d.t.Errorf("PUT Content-Type = %q", ct)
		}
		d.bodies[r.URL.EscapedPath()] = string(body)
		w.WriteHeader(http.StatusCreated)
	case "DELETE":
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

const eventsPath = "/calendar/dav/abc@group.calendar.google.com/events/"

func TestClientSummaryReadsDisplayName(t *testing.T) {
	d, c := newDAV(t)
	name, err := c.Summary(context.Background(), testCal)
	if err != nil {
		t.Fatal(err)
	}
	if name != "Super Duper" {
		t.Errorf("name = %q", name)
	}
	if !reflect.DeepEqual(d.reqs, []string{"PROPFIND " + eventsPath}) {
		t.Errorf("requests = %v", d.reqs)
	}
}

func TestClientListParsesResources(t *testing.T) {
	d, c := newDAV(t)
	d.report = `<?xml version="1.0" encoding="UTF-8"?>
<D:multistatus xmlns:D="DAV:" xmlns:caldav="urn:ietf:params:xml:ns:caldav">
 <D:response><D:href>` + eventsPath + `sdc-1%40superduper.ics</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status><D:prop>
  <caldav:calendar-data>BEGIN:VCALENDAR
BEGIN:VEVENT
UID:sdc-1@superduper
X-SDC-HASH:h1
END:VEVENT
BEGIN:VEVENT
UID:sdc-1@superduper
RECURRENCE-ID:20261202T095000Z
END:VEVENT
END:VCALENDAR
</caldav:calendar-data></D:prop></D:propstat></D:response>
 <D:response><D:href>` + eventsPath + `hand.ics</D:href><D:propstat><D:status>HTTP/1.1 200 OK</D:status><D:prop>
  <caldav:calendar-data>BEGIN:VCALENDAR&#13;
BEGIN:VEVENT&#13;
UID:hand&#13;
SUMMARY:Tom &amp; Jerry&#13;
END:VEVENT&#13;
END:VCALENDAR&#13;
</caldav:calendar-data></D:prop></D:propstat></D:response>
 <D:response><D:href>` + eventsPath + `</D:href><D:propstat><D:status>HTTP/1.1 404 Not Found</D:status><D:prop><caldav:calendar-data/></D:prop></D:propstat></D:response>
</D:multistatus>`
	got, err := c.List(context.Background(), testCal)
	if err != nil {
		t.Fatal(err)
	}
	want := []Event{
		{Href: eventsPath + "sdc-1%40superduper.ics", UID: "sdc-1@superduper", Hash: "h1", Overridden: true},
		{Href: eventsPath + "hand.ics", UID: "hand"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List =\n%+v\nwant\n%+v", got, want)
	}
	if !reflect.DeepEqual(d.reqs, []string{"REPORT " + eventsPath}) {
		t.Errorf("requests = %v", d.reqs)
	}
}

func TestClientPutStoresAtUIDPath(t *testing.T) {
	d, c := newDAV(t)
	ev := Event{UID: "sdc-1@superduper", ICS: []byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")}
	if err := c.Put(context.Background(), testCal, ev); err != nil {
		t.Fatal(err)
	}
	p := eventsPath + "sdc-1@superduper.ics"
	if d.bodies[p] != string(ev.ICS) {
		t.Errorf("bodies = %v", d.bodies)
	}
}

func TestClientDeleteTreatsMissingAsDone(t *testing.T) {
	d, c := newDAV(t)
	href := eventsPath + "gone.ics"
	d.status["DELETE "+href] = http.StatusNotFound
	if err := c.Delete(context.Background(), testCal, href); err != nil {
		t.Errorf("404 on delete: %v", err)
	}
	d.status["DELETE "+href] = http.StatusGone
	if err := c.Delete(context.Background(), testCal, href); err != nil {
		t.Errorf("410 on delete: %v", err)
	}
	d.status["DELETE "+href] = http.StatusInternalServerError
	if err := c.Delete(context.Background(), testCal, href); err == nil {
		t.Error("500 on delete: want error")
	}
}

func TestClientDeleteRefusesOtherCalendars(t *testing.T) {
	d, c := newDAV(t)
	err := c.Delete(context.Background(), testCal, "/calendar/dav/owner@gmail.com/events/x.ics")
	if err == nil {
		t.Fatal("deleting outside the mirror calendar must fail")
	}
	if len(d.reqs) != 0 {
		t.Errorf("requests = %v, want none", d.reqs)
	}
}

func TestClientWrongPasswordNamesTheSecrets(t *testing.T) {
	_, c := newDAV(t)
	c.pass = "wrong"
	_, err := c.Summary(context.Background(), testCal)
	if err == nil || !strings.Contains(err.Error(), "GOOGLE_APP_PASSWORD") {
		t.Errorf("err = %v, want a hint naming GOOGLE_APP_PASSWORD", err)
	}
}

func TestClientRetriesRateLimit(t *testing.T) {
	d, c := newDAV(t)
	var slept []time.Duration
	c.sleep = func(dur time.Duration) {
		slept = append(slept, dur)
		delete(d.status, "PROPFIND "+eventsPath) // the next attempt succeeds
	}
	d.status["PROPFIND "+eventsPath] = http.StatusTooManyRequests
	d.headers["PROPFIND "+eventsPath] = "20"
	if _, err := c.Summary(context.Background(), testCal); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(slept, []time.Duration{20 * time.Second}) {
		t.Errorf("slept = %v, want [20s]", slept)
	}
}

func TestWithRetryRetriesRateLimit(t *testing.T) {
	calls := 0
	var slept []time.Duration
	err := withRetry(func() error {
		calls++
		if calls <= 2 {
			return &HTTPError{Code: 503}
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
		return &HTTPError{Code: 429}
	}, func(time.Duration) {})
	if err == nil {
		t.Fatal("want error after 7 attempts")
	}
	if calls != 7 { // waits 1+2+4+8+16+32 = 63s, enough for a per-minute quota to reset
		t.Errorf("calls = %d, want 7", calls)
	}
}

func TestWithRetryDoesNotRetryOtherErrors(t *testing.T) {
	for _, e := range []error{&HTTPError{Code: 404}, &HTTPError{Code: 403}, &HTTPError{Code: 409}, errors.New("network")} {
		calls := 0
		_ = withRetry(func() error { calls++; return e }, func(time.Duration) {})
		if calls != 1 {
			t.Errorf("%v: calls = %d, want 1", e, calls)
		}
	}
}

func TestWithRetryCapsRetryAfter(t *testing.T) {
	var slept []time.Duration
	calls := 0
	_ = withRetry(func() error {
		calls++
		if calls == 1 {
			return &HTTPError{Code: 429, RetryAfter: "3600"}
		}
		return nil
	}, func(d time.Duration) { slept = append(slept, d) })
	if !reflect.DeepEqual(slept, []time.Duration{64 * time.Second}) {
		t.Errorf("slept = %v, want [64s]", slept)
	}
}
