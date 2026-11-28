package gcal

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is Google's CalDAV endpoint for app-password logins. A
// calendar's events live at <base><calendar ID>/events/.
const DefaultBaseURL = "https://www.google.com/calendar/dav/"

// MirrorCalendarName is the name of the dedicated mirror calendar.
const MirrorCalendarName = "Super Duper"

// CheckMirror refuses to sync into anything but the dedicated mirror calendar:
// the ID must be a secondary calendar (never "primary" or the owner's address)
// and the calendar must be named MirrorCalendarName. The app password can
// reach every calendar of the account, so this is the "dedicated calendar
// only" rule the spec requires.
func CheckMirror(ctx context.Context, api API, calID string) error {
	if calID == "" || calID == "primary" || !strings.HasSuffix(calID, "@group.calendar.google.com") {
		return fmt.Errorf("MIRROR_CALENDAR_ID %q is not a secondary calendar; refusing to sync", calID)
	}
	name, err := api.Summary(ctx, calID)
	if err != nil {
		return fmt.Errorf("read mirror calendar: %w", err)
	}
	if name != MirrorCalendarName {
		return fmt.Errorf("calendar %q is named %q, not %q; refusing to sync", calID, name, MirrorCalendarName)
	}
	return nil
}

// NewAPI returns an API backed by Google Calendar over CalDAV, logged in with
// the owner's Gmail address and an app password.
func NewAPI(email, appPassword string) API {
	return newClient(DefaultBaseURL, email, appPassword, &http.Client{Timeout: 30 * time.Second})
}

type client struct {
	base       *url.URL // DefaultBaseURL, or a test server
	user, pass string
	http       *http.Client
	sleep      func(time.Duration)
}

func newClient(base, user, pass string, hc *http.Client) *client {
	u, err := url.Parse(base)
	if err != nil {
		panic(err) // base is a constant or a test server URL
	}
	return &client{base: u, user: user, pass: pass, http: hc, sleep: time.Sleep}
}

// eventsPath is the unescaped path of a calendar's events collection.
func (c *client) eventsPath(calID string) string {
	return c.base.Path + calID + "/events/"
}

func (c *client) eventsURL(calID string) string {
	return c.base.Scheme + "://" + c.base.Host + c.base.EscapedPath() + url.PathEscape(calID) + "/events/"
}

type multistatus struct {
	XMLName   xml.Name `xml:"DAV: multistatus"`
	Responses []struct {
		Href     string `xml:"DAV: href"`
		Propstat []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				DisplayName  string `xml:"DAV: displayname"`
				CalendarData string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

func okStatus(s string) bool { return strings.Contains(s, " 200 ") }

func (c *client) Summary(ctx context.Context, calID string) (string, error) {
	body := `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:displayname/></d:prop></d:propfind>`
	resp, err := c.send(ctx, "PROPFIND", c.eventsURL(calID), "0", "application/xml; charset=utf-8", []byte(body), 207)
	if err != nil {
		return "", err
	}
	var ms multistatus
	if err := xml.Unmarshal(resp, &ms); err != nil {
		return "", fmt.Errorf("read calendar name: %w", err)
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if okStatus(ps.Status) {
				return ps.Prop.DisplayName, nil
			}
		}
	}
	return "", errors.New("read calendar name: no displayname in the answer")
}

const listQuery = `<?xml version="1.0" encoding="utf-8"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
<d:prop><d:getetag/><c:calendar-data/></d:prop>
<c:filter><c:comp-filter name="VCALENDAR"><c:comp-filter name="VEVENT"/></c:comp-filter></c:filter>
</c:calendar-query>`

func (c *client) List(ctx context.Context, calID string) ([]Event, error) {
	resp, err := c.send(ctx, "REPORT", c.eventsURL(calID), "1", "application/xml; charset=utf-8", []byte(listQuery), 207)
	if err != nil {
		return nil, err
	}
	var ms multistatus
	if err := xml.Unmarshal(resp, &ms); err != nil {
		return nil, fmt.Errorf("read event list: %w", err)
	}
	var out []Event
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if !okStatus(ps.Status) || ps.Prop.CalendarData == "" {
				continue
			}
			uid, hash, overridden := parseICal(ps.Prop.CalendarData)
			out = append(out, Event{Href: r.Href, UID: uid, Hash: hash, Overridden: overridden})
		}
	}
	return out, nil
}

// Put creates the event. Google stores it at events/<UID>.ics. The reconciler
// deletes an event before writing it again: Google answers 409 to an overwrite
// of an event that was once deleted and created again (seen 2026-11-28).
func (c *client) Put(ctx context.Context, calID string, ev Event) error {
	_, err := c.send(ctx, "PUT", c.eventsURL(calID)+url.PathEscape(ev.UID)+".ics", "", "text/calendar; charset=utf-8", ev.ICS, 201, 204)
	return err
}

// Delete removes the resource at href, a path List returned. It refuses paths
// outside calID's events, and treats an already missing event as deleted.
func (c *client) Delete(ctx context.Context, calID, href string) error {
	p, err := url.PathUnescape(href)
	if err != nil || !strings.HasPrefix(p, c.eventsPath(calID)) || strings.Contains(p, "/../") {
		return fmt.Errorf("refusing to delete %q: not in calendar %s", href, calID)
	}
	_, err = c.send(ctx, "DELETE", c.base.Scheme+"://"+c.base.Host+href, "", "", nil, 200, 204)
	var he *HTTPError
	if errors.As(err, &he) && (he.Code == http.StatusNotFound || he.Code == http.StatusGone) {
		return nil // already deleted
	}
	return err
}

// HTTPError is an answer from Google with an unexpected status.
type HTTPError struct {
	Method, URL string
	Code        int
	RetryAfter  string // the Retry-After header, if any
	Body        string // start of the answer, for the log
}

func (e *HTTPError) Error() string {
	if e.Code == http.StatusUnauthorized {
		return fmt.Sprintf("%s %s: Google refused the login (HTTP 401); check GOOGLE_EMAIL and GOOGLE_APP_PASSWORD", e.Method, e.URL)
	}
	return fmt.Sprintf("%s %s: HTTP %d %s", e.Method, e.URL, e.Code, e.Body)
}

// send makes one request, retried while Google rate-limits, and returns the
// answer's body when its status is one of ok.
func (c *client) send(ctx context.Context, method, target, depth, ctype string, body []byte, ok ...int) ([]byte, error) {
	var out []byte
	err := withRetry(func() error {
		req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.SetBasicAuth(c.user, c.pass)
		if depth != "" {
			req.Header.Set("Depth", depth)
		}
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			return err
		}
		if !slices.Contains(ok, resp.StatusCode) {
			short := strings.TrimSpace(string(b))
			if len(short) > 200 {
				short = short[:200]
			}
			return &HTTPError{Method: method, URL: target, Code: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After"), Body: short}
		}
		out = b
		return nil
	}, c.sleep)
	return out, err
}

const (
	maxAttempts = 7                // waits 1+2+4+8+16+32 = 63s in total, past a per-minute quota window
	maxWait     = 64 * time.Second // cap on a server-sent Retry-After
)

// withRetry runs fn up to maxAttempts times while Google reports a rate limit
// or a passing overload (429 or 503). Between attempts it sleeps for the
// server's Retry-After (capped at maxWait) or else 1s, 2s, 4s, ... Other
// errors return at once.
func withRetry(fn func() error, sleep func(time.Duration)) error {
	wait := time.Second
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err = fn(); err == nil || !isRateLimit(err) {
			return err
		}
		if attempt < maxAttempts {
			d := wait
			if ra, ok := retryAfter(err); ok {
				d = min(ra, maxWait)
			}
			sleep(d)
			wait *= 2
		}
	}
	return fmt.Errorf("still rate-limited after %d attempts: %w", maxAttempts, err)
}

func retryAfter(err error) (time.Duration, bool) {
	var he *HTTPError
	if !errors.As(err, &he) || he.RetryAfter == "" {
		return 0, false
	}
	secs, convErr := strconv.Atoi(he.RetryAfter)
	if convErr != nil || secs < 0 {
		return 0, false
	}
	return time.Duration(secs) * time.Second, true
}

func isRateLimit(err error) bool {
	var he *HTTPError
	return errors.As(err, &he) && (he.Code == http.StatusTooManyRequests || he.Code == http.StatusServiceUnavailable)
}
