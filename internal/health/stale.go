// Package health detects a routine that has stopped refreshing jobs.
package health

import (
	"sort"
	"time"

	"superduper/internal/model"
	"superduper/internal/repo"
)

// Slack is added to a job's cadence before it counts as stale.
const Slack = 12 * time.Hour

// StaleJobs returns the sorted IDs of active jobs that still have a request
// file, have run at least once, and whose last run is older than their
// cadence plus Slack. Jobs with cadence "once" are never stale.
func StaleJobs(s *repo.Snapshot, now time.Time) []string {
	var out []string
	for id, j := range s.Jobs {
		if j.Status != model.StatusActive || j.LastRun == nil {
			continue
		}
		if _, ok := s.Requests[id]; !ok {
			continue
		}
		var cadence time.Duration
		switch j.Cadence {
		case model.CadenceDaily:
			cadence = 24 * time.Hour
		case model.CadenceWeekly:
			cadence = 7 * 24 * time.Hour
		default:
			continue
		}
		if now.Sub(*j.LastRun) > cadence+Slack {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
