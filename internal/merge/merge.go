// Package merge computes the merged view the owner sees (spec "Merge").
// The desktop app and the mirror syncer both use it.
package merge

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"superduper/internal/model"
	"superduper/internal/repo"
)

// Item is a merged event plus the occurrence dates cancelled on it.
type Item struct {
	model.Event
	ExDates []string // YYYY-MM-DD occurrence dates cancelled via "<id>@<date>"; sorted
}

// SplitKey splits an occurrence key "<id>@<YYYY-MM-DD>" into its ID and date.
// A key without a valid date suffix is returned whole with an empty date.
func SplitKey(key string) (id, date string) {
	i := strings.LastIndexByte(key, '@')
	if i < 0 {
		return key, ""
	}
	if _, err := time.Parse(time.DateOnly, key[i+1:]); err != nil {
		return key, ""
	}
	return key[:i], key[i+1:]
}

// View returns:
//
//	events of jobs that still have a request file ∪ manual events
//	− cancelled (whole events by ID, single occurrences by <id>@<date>)
//	then overrides applied to Claude-produced events,
//
// sorted by start time, then ID. Events whose times don't parse sort last.
func View(s *repo.Snapshot) []Item {
	whole := map[string]bool{}
	occ := map[string][]string{}
	for _, key := range s.Cancelled {
		id, date := SplitKey(key)
		if date == "" {
			whole[id] = true
		} else {
			occ[id] = append(occ[id], date)
		}
	}

	var out []Item
	add := func(e model.Event) {
		if whole[e.ID] {
			return
		}
		if e.JobID != model.ManualJobID {
			if o, ok := s.Overrides[e.ID]; ok {
				e = applyOverride(e, o)
			}
		}
		it := Item{Event: e}
		if e.RRule != nil {
			if d := occ[e.ID]; len(d) > 0 {
				it.ExDates = append([]string(nil), d...)
				sort.Strings(it.ExDates)
			}
		}
		out = append(out, it)
	}

	for job, evs := range s.Events {
		if _, ok := s.Requests[job]; !ok {
			continue
		}
		for _, e := range evs {
			add(e)
		}
	}
	for _, e := range s.Manual {
		add(e)
	}

	sort.SliceStable(out, func(i, j int) bool {
		si, _, ei := out[i].Bounds()
		sj, _, ej := out[j].Bounds()
		switch {
		case ei != nil && ej != nil:
			return out[i].ID < out[j].ID
		case ei != nil:
			return false
		case ej != nil:
			return true
		case !si.Equal(sj):
			return si.Before(sj)
		default:
			return out[i].ID < out[j].ID
		}
	})
	return out
}

// applyOverride copies the override's fields over the event. If the result
// can't be decoded (a bad override value), the event is returned unchanged;
// validate reports the bad override.
func applyOverride(e model.Event, o model.Override) model.Event {
	b, err := json.Marshal(e)
	if err != nil {
		return e
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return e
	}
	for k, v := range o {
		m[k] = v
	}
	b, err = json.Marshal(m)
	if err != nil {
		return e
	}
	var out model.Event
	if err := json.Unmarshal(b, &out); err != nil {
		return e
	}
	out.ID, out.JobID = e.ID, e.JobID
	return out
}
