// Package repo loads a data repo checkout into a Snapshot.
package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strings"

	"superduper/internal/model"
)

// FileError records a file that exists but could not be parsed.
type FileError struct {
	Path string
	Err  error
}

func (e FileError) Error() string { return e.Path + ": " + e.Err.Error() }

// Snapshot is everything in the data repo that the merge and validation need.
type Snapshot struct {
	SchemaVersion string                   // trimmed contents of schema_version; "" if missing
	Requests      map[string][]byte        // job ID → raw request file bytes
	Jobs          map[string]model.Job     // job ID (from file name) → job
	Events        map[string][]model.Event // job ID (from file name) → events
	Manual        []model.Event
	Overrides     map[string]model.Override // key: event ID
	Cancelled     []string
	FileErrors    []FileError // parse failures; the file's data is left out
}

// Load reads requests/*.md, jobs/*.md, events/*.json, manual.json,
// overrides.json, cancelled.json and schema_version. Missing files and
// directories are empty, not errors. It returns an error only for I/O
// failures other than not-exist.
func Load(fsys fs.FS) (*Snapshot, error) {
	s := &Snapshot{
		Requests:  map[string][]byte{},
		Jobs:      map[string]model.Job{},
		Events:    map[string][]model.Event{},
		Overrides: map[string]model.Override{},
	}

	if b, ok, err := readOptional(fsys, "schema_version"); err != nil {
		return nil, err
	} else if ok {
		s.SchemaVersion = strings.TrimSpace(string(b))
	}

	err := eachFile(fsys, "requests/*.md", func(p string, b []byte) {
		s.Requests[jobID(p)] = b
	})
	if err != nil {
		return nil, err
	}
	err = eachFile(fsys, "jobs/*.md", func(p string, b []byte) {
		j, err := model.ParseJob(b)
		if err != nil {
			s.FileErrors = append(s.FileErrors, FileError{p, err})
			return
		}
		s.Jobs[jobID(p)] = j
	})
	if err != nil {
		return nil, err
	}
	err = eachFile(fsys, "events/*.json", func(p string, b []byte) {
		evs, err := decodeEvents(b)
		if err != nil {
			s.FileErrors = append(s.FileErrors, FileError{p, err})
			return
		}
		s.Events[jobID(p)] = evs
	})
	if err != nil {
		return nil, err
	}

	if b, ok, err := readOptional(fsys, "manual.json"); err != nil {
		return nil, err
	} else if ok {
		if evs, err := decodeEvents(b); err != nil {
			s.FileErrors = append(s.FileErrors, FileError{"manual.json", err})
		} else {
			s.Manual = evs
		}
	}
	if err := decodeOptional(fsys, "overrides.json", &s.Overrides, s); err != nil {
		return nil, err
	}
	if s.Overrides == nil { // "null" in the file
		s.Overrides = map[string]model.Override{}
	}
	if err := decodeOptional(fsys, "cancelled.json", &s.Cancelled, s); err != nil {
		return nil, err
	}
	return s, nil
}

// decodeEvents decodes an event array, rejecting unknown fields so that a typo
// such as "reminder" for "reminders" is an error instead of a silent no-op.
func decodeEvents(b []byte) ([]model.Event, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var evs []model.Event
	if err := dec.Decode(&evs); err != nil {
		return nil, err
	}
	return evs, nil
}

func jobID(p string) string {
	base := path.Base(p)
	return strings.TrimSuffix(base, path.Ext(base))
}

func readOptional(fsys fs.FS, name string) ([]byte, bool, error) {
	b, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// decodeOptional unmarshals name into v. A parse failure is recorded in
// s.FileErrors and leaves v at its zero value.
func decodeOptional[T any](fsys fs.FS, name string, v *T, s *Snapshot) error {
	b, ok, err := readOptional(fsys, name)
	if err != nil || !ok {
		return err
	}
	var tmp T
	if err := json.Unmarshal(b, &tmp); err != nil {
		s.FileErrors = append(s.FileErrors, FileError{name, err})
		return nil
	}
	*v = tmp
	return nil
}

func eachFile(fsys fs.FS, pattern string, fn func(p string, b []byte)) error {
	matches, err := fs.Glob(fsys, pattern)
	if err != nil {
		return err
	}
	for _, p := range matches {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		fn(p, b)
	}
	return nil
}
