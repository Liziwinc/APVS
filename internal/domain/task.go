package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Filter identifies an image processing filter.
type Filter string

const (
	FilterGrayscale Filter = "grayscale"
	FilterBlur      Filter = "blur"
	FilterInvert    Filter = "invert"
)

// ErrInvalidFilter indicates that a filter value is not supported.
var ErrInvalidFilter = errors.New("invalid filter")

// ParseFilter validates and normalizes a filter value.
func ParseFilter(raw string) (Filter, error) {
	filter := Filter(strings.ToLower(strings.TrimSpace(raw)))
	switch filter {
	case FilterGrayscale, FilterBlur, FilterInvert:
		return filter, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidFilter, raw)
	}
}

// Status describes the lifecycle state of a task.
type Status string

const (
	StatusPending Status = "pending"
	StatusDone    Status = "done"
	StatusFailed  Status = "failed"
)

// ErrInvalidStatus indicates that a status value is not supported.
var ErrInvalidStatus = errors.New("invalid status")

// ErrTaskNotFound indicates that a task does not exist.
var ErrTaskNotFound = errors.New("task not found")

// ParseStatus validates and normalizes a status value.
func ParseStatus(raw string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(raw)))
	switch status {
	case StatusPending, StatusDone, StatusFailed:
		return status, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, raw)
	}
}

// Valid reports whether the status is a known task state.
func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusDone, StatusFailed:
		return true
	default:
		return false
	}
}

// Terminal reports whether the status is a final task state.
func (s Status) Terminal() bool {
	return s == StatusDone || s == StatusFailed
}

// Task is a single image processing task stored by the API.
type Task struct {
	ID         string
	BatchID    string
	Filename   string
	Filter     Filter
	Status     Status
	WorkerID   *string
	DurationMS *int64
	Error      *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Result is a worker result delivered through the image_results queue.
type Result struct {
	TaskID     string
	Status     Status
	WorkerID   string
	DurationMS int64
	Error      *string
}

// MaxResultErrorRunes bounds the worker error text stored in SQLite. A worker
// bug or a verbose stack trace must not inflate the database and the JSON
// response of GET /api/tasks.
const MaxResultErrorRunes = 1024

// TruncateResultError shortens a worker error to MaxResultErrorRunes runes.
func TruncateResultError(text string) string {
	if utf8.RuneCountInString(text) <= MaxResultErrorRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:MaxResultErrorRunes])
}

// Validate checks that a result has a terminal status and required fields.
func (r Result) Validate() error {
	if strings.TrimSpace(r.TaskID) == "" {
		return errors.New("task id is empty")
	}
	if !r.Status.Valid() || !r.Status.Terminal() {
		return fmt.Errorf("%w: %q", ErrInvalidStatus, r.Status)
	}
	if strings.TrimSpace(r.WorkerID) == "" {
		return errors.New("worker id is empty")
	}
	if r.DurationMS < 0 {
		return errors.New("duration_ms must be non-negative")
	}
	if r.Status == StatusDone && r.Error != nil {
		return errors.New("done result must not contain error")
	}
	if r.Status == StatusFailed && (r.Error == nil || strings.TrimSpace(*r.Error) == "") {
		return errors.New("failed result must contain error")
	}
	return nil
}
