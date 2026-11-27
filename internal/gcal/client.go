package gcal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

// Scope is the OAuth scope the syncer asks for: only calendars this app
// created. Risk R5 may force the full "https://www.googleapis.com/auth/calendar".
const Scope = "https://www.googleapis.com/auth/calendar.app.created"

// MirrorCalendarName is the name of the dedicated mirror calendar.
const MirrorCalendarName = "Super Duper"

// OAuthConfig returns the installed-app OAuth config for Scope.
func OAuthConfig(clientID, clientSecret, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     google.Endpoint,
		RedirectURL:  redirectURL,
		Scopes:       []string{Scope},
	}
}

// NewAPI returns an API backed by Google Calendar, authenticated as the owner
// through a refresh token.
func NewAPI(ctx context.Context, clientID, clientSecret, refreshToken string) (API, error) {
	ts := OAuthConfig(clientID, clientSecret, "").TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken})
	svc, err := calendar.NewService(ctx, option.WithTokenSource(ts))
	if err != nil {
		return nil, err
	}
	return &service{svc: svc, sleep: time.Sleep}, nil
}

// CreateMirrorCalendar creates the dedicated calendar and returns its ID.
func CreateMirrorCalendar(ctx context.Context, client *http.Client, tz string) (string, error) {
	svc, err := calendar.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return "", err
	}
	c, err := svc.Calendars.Insert(&calendar.Calendar{Summary: MirrorCalendarName, TimeZone: tz}).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("create calendar %q: %w", MirrorCalendarName, err)
	}
	return c.Id, nil
}

type service struct {
	svc   *calendar.Service
	sleep func(time.Duration)
}

func (s *service) List(ctx context.Context, calID string) ([]*calendar.Event, error) {
	var out []*calendar.Event
	token := ""
	for {
		var page *calendar.Events
		err := withRetry(func() error {
			var err error
			page, err = s.svc.Events.List(calID).Context(ctx).
				ShowDeleted(false).SingleEvents(false).MaxResults(2500).PageToken(token).Do()
			return err
		}, s.sleep)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		if page.NextPageToken == "" {
			return out, nil
		}
		token = page.NextPageToken
	}
}

func (s *service) Insert(ctx context.Context, calID string, ev *calendar.Event) error {
	return withRetry(func() error {
		_, err := s.svc.Events.Insert(calID, ev).Context(ctx).Do()
		return err
	}, s.sleep)
}

func (s *service) Update(ctx context.Context, calID, googleID string, ev *calendar.Event) error {
	return withRetry(func() error {
		_, err := s.svc.Events.Update(calID, googleID, ev).Context(ctx).Do()
		return err
	}, s.sleep)
}

func (s *service) Delete(ctx context.Context, calID, googleID string) error {
	err := withRetry(func() error {
		return s.svc.Events.Delete(calID, googleID).Context(ctx).Do()
	}, s.sleep)
	if isGone(err) {
		return nil // already deleted
	}
	return err
}

const maxAttempts = 5

// withRetry runs fn up to maxAttempts times while Google reports a rate limit
// (429, or 403 with reason rateLimitExceeded / userRateLimitExceeded), sleeping
// 1s, 2s, 4s, 8s between attempts. Other errors return at once.
func withRetry(fn func() error, sleep func(time.Duration)) error {
	wait := time.Second
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err = fn(); err == nil || !isRateLimit(err) {
			return err
		}
		if attempt < maxAttempts {
			sleep(wait)
			wait *= 2
		}
	}
	return fmt.Errorf("still rate-limited after %d attempts: %w", maxAttempts, err)
}

func isRateLimit(err error) bool {
	var ge *googleapi.Error
	if !errors.As(err, &ge) {
		return false
	}
	if ge.Code == http.StatusTooManyRequests {
		return true
	}
	if ge.Code == http.StatusForbidden {
		for _, it := range ge.Errors {
			if it.Reason == "rateLimitExceeded" || it.Reason == "userRateLimitExceeded" {
				return true
			}
		}
	}
	return false
}

func isGone(err error) bool {
	var ge *googleapi.Error
	return errors.As(err, &ge) && (ge.Code == http.StatusNotFound || ge.Code == http.StatusGone)
}
