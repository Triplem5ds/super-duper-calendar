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

	have := map[string]*calendar.Event{}
	var stale []string
	for _, e := range existing {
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

	for _, gid := range stale {
		if err := api.Delete(ctx, calID, gid); err != nil {
			return res, fmt.Errorf("delete %s: %w", gid, err)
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
		case cur.ExtendedProperties.Private[PropHash] != g.ExtendedProperties.Private[PropHash]:
			if err := api.Update(ctx, calID, cur.Id, g); err != nil {
				return res, fmt.Errorf("update %s: %w", id, err)
			}
			res.Updated++
		default:
			res.Unchanged++
		}
	}
	return res, nil
}
