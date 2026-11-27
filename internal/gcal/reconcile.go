package gcal

import (
	"context"
	"fmt"

	"google.golang.org/api/calendar/v3"

	"superduper/internal/merge"
)

// API is the part of the Google Calendar API the syncer uses. Every call names
// the calendar explicitly; the syncer only ever passes the mirror calendar ID.
type API interface {
	Summary(ctx context.Context, calID string) (string, error)         // the calendar's name
	List(ctx context.Context, calID string) ([]*calendar.Event, error) // all events, all pages
	Insert(ctx context.Context, calID string, ev *calendar.Event) error
	Update(ctx context.Context, calID, googleID string, ev *calendar.Event) error
	Delete(ctx context.Context, calID, googleID string) error
}

// Result counts what Reconcile did.
type Result struct {
	Inserted, Updated, Deleted, Unchanged int
	Warnings                              []string
}

// Reconcile makes calendar calID equal to desired. It holds no state: events are
// matched by the private PropID property, and PropHash decides whether an event
// changed. Events without PropID, extra events sharing a PropID (the first one
// listed is kept), and events no longer desired are deleted. It stops at the
// first API error; the next run repairs whatever is left.
func Reconcile(ctx context.Context, api API, calID string, desired []merge.Item) (Result, error) {
	var res Result

	want := make(map[string]*calendar.Event, len(desired))
	order := make([]string, 0, len(desired))
	for _, it := range desired {
		g, warns, err := ToGoogle(it)
		if err != nil {
			return res, err
		}
		res.Warnings = append(res.Warnings, warns...)
		if _, dup := want[it.ID]; !dup {
			order = append(order, it.ID)
		}
		want[it.ID] = g
	}

	existing, err := api.List(ctx, calID)
	if err != nil {
		return res, fmt.Errorf("list mirror calendar: %w", err)
	}

	// Exceptions are single occurrences changed in Google (e.g. edited on the
	// phone). They carry the master's sdc_id, so they are kept apart: they never
	// count as the match for an ID, and a master that has them is recreated,
	// which overwrites the Google-side edit as the spec requires.
	exceptions := map[string][]string{} // master Google ID → exception Google IDs
	var masters []*calendar.Event
	for _, e := range existing {
		if e.RecurringEventId != "" {
			exceptions[e.RecurringEventId] = append(exceptions[e.RecurringEventId], e.Id)
			continue
		}
		masters = append(masters, e)
	}

	have := map[string]*calendar.Event{}
	var stale []string
	for _, e := range masters {
		id := ""
		if e.ExtendedProperties != nil {
			id = e.ExtendedProperties.Private[PropID]
		}
		_, wanted := want[id]
		_, kept := have[id]
		if id == "" || !wanted || kept {
			stale = append(stale, e.Id)
			continue
		}
		have[id] = e
	}

	deleteSeries := func(gid string) error {
		for _, x := range exceptions[gid] {
			if err := api.Delete(ctx, calID, x); err != nil {
				return fmt.Errorf("delete %s: %w", x, err)
			}
		}
		delete(exceptions, gid)
		if err := api.Delete(ctx, calID, gid); err != nil {
			return fmt.Errorf("delete %s: %w", gid, err)
		}
		return nil
	}

	for _, gid := range stale {
		if err := deleteSeries(gid); err != nil {
			return res, err
		}
		res.Deleted++
	}

	for _, id := range order {
		g := want[id]
		cur, ok := have[id]
		switch {
		case !ok:
			if err := api.Insert(ctx, calID, g); err != nil {
				return res, fmt.Errorf("insert %s: %w", id, err)
			}
			res.Inserted++
		case len(exceptions[cur.Id]) > 0:
			if err := deleteSeries(cur.Id); err != nil {
				return res, err
			}
			if err := api.Insert(ctx, calID, g); err != nil {
				return res, fmt.Errorf("insert %s: %w", id, err)
			}
			res.Updated++
		case cur.ExtendedProperties.Private[PropHash] != g.ExtendedProperties.Private[PropHash]:
			if err := api.Update(ctx, calID, cur.Id, g); err != nil {
				return res, fmt.Errorf("update %s: %w", id, err)
			}
			res.Updated++
		default:
			res.Unchanged++
		}
	}

	// Exceptions whose master is gone or was never ours.
	for master, xs := range exceptions {
		for _, x := range xs {
			if err := api.Delete(ctx, calID, x); err != nil {
				return res, fmt.Errorf("delete %s (occurrence of %s): %w", x, master, err)
			}
		}
	}
	return res, nil
}
