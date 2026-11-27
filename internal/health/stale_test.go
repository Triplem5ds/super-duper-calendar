package health

import (
	"reflect"
	"testing"
	"time"

	"superduper/internal/model"
	"superduper/internal/repo"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) *time.Time { t := now.Add(-d); return &t }

func snapWith(jobs map[string]model.Job, withRequest ...string) *repo.Snapshot {
	s := &repo.Snapshot{Requests: map[string][]byte{}, Jobs: jobs}
	for _, id := range withRequest {
		s.Requests[id] = []byte("r")
	}
	return s
}

func TestStaleDaily(t *testing.T) {
	s := snapWith(map[string]model.Job{
		"late":  {Status: model.StatusActive, Cadence: model.CadenceDaily, LastRun: ago(36*time.Hour + time.Minute)},
		"fresh": {Status: model.StatusActive, Cadence: model.CadenceDaily, LastRun: ago(35*time.Hour + 59*time.Minute)},
	}, "late", "fresh")
	if got := StaleJobs(s, now); !reflect.DeepEqual(got, []string{"late"}) {
		t.Errorf("StaleJobs = %v, want [late]", got)
	}
}

func TestStaleWeekly(t *testing.T) {
	s := snapWith(map[string]model.Job{
		"late":  {Status: model.StatusActive, Cadence: model.CadenceWeekly, LastRun: ago(180*time.Hour + time.Minute)},
		"fresh": {Status: model.StatusActive, Cadence: model.CadenceWeekly, LastRun: ago(179 * time.Hour)},
	}, "late", "fresh")
	if got := StaleJobs(s, now); !reflect.DeepEqual(got, []string{"late"}) {
		t.Errorf("StaleJobs = %v, want [late]", got)
	}
}

func TestStaleIgnoresOnceDoneFailedAndDeleted(t *testing.T) {
	old := ago(30 * 24 * time.Hour)
	s := snapWith(map[string]model.Job{
		"once":    {Status: model.StatusActive, Cadence: model.CadenceOnce, LastRun: old},
		"done":    {Status: model.StatusDone, Cadence: model.CadenceDaily, LastRun: old},
		"failed":  {Status: model.StatusFailed, Cadence: model.CadenceDaily, LastRun: old},
		"deleted": {Status: model.StatusActive, Cadence: model.CadenceDaily, LastRun: old},
	}, "once", "done", "failed")
	if got := StaleJobs(s, now); len(got) != 0 {
		t.Errorf("StaleJobs = %v, want none", got)
	}
}

func TestStaleIgnoresNeverRun(t *testing.T) {
	s := snapWith(map[string]model.Job{"new": {Status: model.StatusActive, Cadence: model.CadenceDaily}}, "new")
	if got := StaleJobs(s, now); len(got) != 0 {
		t.Errorf("StaleJobs = %v, want none", got)
	}
}
