package gcal

import (
	"context"
	"fmt"

	"superduper/internal/merge"
)

// API is the part of Google CalDAV the syncer uses. Every call names the
// calendar explicitly; the syncer only ever passes the mirror calendar ID.
type API interface {
	Summary(ctx context.Context, calID string) (string, error) // the calendar's name
	List(ctx context.Context, calID string) ([]Event, error)   // every event resource
	Put(ctx context.Context, calID string, ev Event) error     // create ev at its UID
	Delete(ctx context.Context, calID, href string) error      // remove a listed resource
}

// Result counts what Reconcile did.
type Result struct {
	Inserted, Updated, Deleted, Unchanged int
	Warnings                              []string
}

// Reconcile makes calendar calID equal to desired. It holds no state: events are
// matched by UID (derived from the Super Duper ID), and X-SDC-HASH decides
// whether an event changed. Resources with an unknown or missing UID, extra
// copies of a UID (the first one listed is kept), and events no longer desired
// are deleted. A changed event, or one holding an occurrence edited in Google,
// is deleted and written again, which overwrites the Google-side edit as the
// spec requires. It stops at the first error; the next run repairs the rest.
func Reconcile(ctx context.Context, api API, calID string, desired []merge.Item) (Result, error) {
	var res Result

	want := make(map[string]Event, len(desired))
	order := make([]string, 0, len(desired))
	for _, it := range desired {
		ev, warns, err := ToICal(it)
		if err != nil {
			return res, err
		}
		res.Warnings = append(res.Warnings, warns...)
		if _, dup := want[ev.UID]; !dup {
			order = append(order, ev.UID)
		}
		want[ev.UID] = ev
	}

	existing, err := api.List(ctx, calID)
	if err != nil {
		return res, fmt.Errorf("list mirror calendar: %w", err)
	}

	have := map[string]Event{}
	var stale []string
	for _, e := range existing {
		_, wanted := want[e.UID]
		_, kept := have[e.UID]
		if e.UID == "" || !wanted || kept {
			stale = append(stale, e.Href)
			continue
		}
		have[e.UID] = e
	}

	for _, href := range stale {
		if err := api.Delete(ctx, calID, href); err != nil {
			return res, fmt.Errorf("delete %s: %w", href, err)
		}
		res.Deleted++
	}

	for _, uid := range order {
		ev := want[uid]
		cur, ok := have[uid]
		switch {
		case !ok:
			if err := api.Put(ctx, calID, ev); err != nil {
				return res, fmt.Errorf("insert %s: %w", uid, err)
			}
			res.Inserted++
		case cur.Overridden || cur.Hash != ev.Hash:
			if err := api.Delete(ctx, calID, cur.Href); err != nil {
				return res, fmt.Errorf("delete %s for rewrite: %w", cur.Href, err)
			}
			if err := api.Put(ctx, calID, ev); err != nil {
				return res, fmt.Errorf("rewrite %s: %w", uid, err)
			}
			res.Updated++
		default:
			res.Unchanged++
		}
	}
	return res, nil
}
