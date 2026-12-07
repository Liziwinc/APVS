package rabbitmq

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"apvs/internal/domain"
)

// TaskMessage is the payload published to the image_tasks queue.
//
// The wire format is fixed: exactly four fields. batch_id and filename are
// deliberately omitted because workers only need paths and the filter.
type TaskMessage struct {
	TaskID     string        `json:"task_id"`
	Filter     domain.Filter `json:"filter"`
	InputPath  string        `json:"input_path"`
	OutputPath string        `json:"output_path"`
}

// NewTaskMessage builds a task message from a task and its resolved paths.
func NewTaskMessage(taskID string, filter domain.Filter, inputPath, outputPath string) TaskMessage {
	return TaskMessage{
		TaskID:     taskID,
		Filter:     filter,
		InputPath:  inputPath,
		OutputPath: outputPath,
	}
}

// Validate checks that the message has all required fields.
func (m TaskMessage) Validate() error {
	if strings.TrimSpace(m.TaskID) == "" {
		return errors.New("task_id is empty")
	}
	if _, err := domain.ParseFilter(string(m.Filter)); err != nil {
		return err
	}
	if err := validateMessagePath(m.InputPath); err != nil {
		return fmt.Errorf("input_path: %w", err)
	}
	if err := validateMessagePath(m.OutputPath); err != nil {
		return fmt.Errorf("output_path: %w", err)
	}
	return nil
}

// validateMessagePath rejects values that a worker could not safely open: an
// embedded NUL or newline truncates/poisons the path in C++, and a relative
// path depends on the worker working directory.
func validateMessagePath(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is empty")
	}
	for _, char := range path {
		if char < 0x20 || char == 0x7f {
			return errors.New("path contains control characters")
		}
	}
	if !filepath.IsAbs(path) {
		return errors.New("path must be absolute")
	}
	if filepath.Clean(path) != path {
		return errors.New("path must be clean")
	}
	return nil
}

// resultMessage is the wire representation of a result from a worker.
type resultMessage struct {
	TaskID     string  `json:"task_id"`
	Status     string  `json:"status"`
	WorkerID   string  `json:"worker_id"`
	DurationMS int64   `json:"duration_ms"`
	Error      *string `json:"error"`
}

// DecodeResult parses and validates a worker result from raw JSON.
func DecodeResult(body []byte) (domain.Result, error) {
	var msg resultMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return domain.Result{}, fmt.Errorf("decode result json: %w", err)
	}
	if msg.Error != nil && strings.TrimSpace(*msg.Error) == "" {
		msg.Error = nil
	}
	if msg.Error != nil {
		// Keep a runaway worker error out of SQLite and the tasks response.
		truncated := domain.TruncateResultError(*msg.Error)
		msg.Error = &truncated
	}

	status, err := domain.ParseStatus(msg.Status)
	if err != nil {
		return domain.Result{}, err
	}

	result := domain.Result{
		TaskID:     msg.TaskID,
		Status:     status,
		WorkerID:   msg.WorkerID,
		DurationMS: msg.DurationMS,
		Error:      msg.Error,
	}
	if err := result.Validate(); err != nil {
		return domain.Result{}, err
	}
	return result, nil
}
