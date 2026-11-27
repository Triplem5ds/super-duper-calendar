package model

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Job status values.
const (
	StatusActive = "active"
	StatusDone   = "done"
	StatusFailed = "failed"
)

// Job cadence values.
const (
	CadenceDaily  = "daily"
	CadenceWeekly = "weekly"
	CadenceOnce   = "once"
)

// Job is jobs/<job-id>.md: YAML front matter plus a markdown interpretation.
type Job struct {
	ID             string     `yaml:"id"`
	Status         string     `yaml:"status"`
	Cadence        string     `yaml:"cadence"`
	RequestHash    string     `yaml:"request_hash"`
	LastRun        *time.Time `yaml:"last_run"`
	LastError      *string    `yaml:"last_error"`
	Assumptions    []string   `yaml:"assumptions"`
	Interpretation string     `yaml:"-"`
}

// ParseJob splits "---\n<yaml>\n---\n<body>" and decodes the YAML front matter.
func ParseJob(data []byte) (Job, error) {
	var j Job
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return j, errors.New("job file: missing front matter")
	}
	rest := text[len("---\n"):]
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		if strings.HasSuffix(rest, "\n---") {
			front, body = strings.TrimSuffix(rest, "\n---"), ""
		} else {
			return j, errors.New("job file: unterminated front matter")
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(front)))
	if err := dec.Decode(&j); err != nil {
		return j, fmt.Errorf("job file front matter: %w", err)
	}
	j.Interpretation = strings.TrimLeft(body, "\n")
	return j, nil
}
