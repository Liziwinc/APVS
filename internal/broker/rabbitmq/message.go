package rabbitmq

import (
	"encoding/json"
	"errors"
	"fmt"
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
	switch m.Filter {
	case domain.FilterGrayscale, domain.FilterBlur, domain.FilterInvert:
	default:
		return fmt.Errorf("%w: %q", domain.ErrInvalidFilter, m.Filter)
	}
	if strings.TrimSpace(m.InputPath) == "" {
		return errors.New("input_path is empty")
	}
	if strings.TrimSpace(m.OutputPath) == "" {
		return errors.New("output_path is empty")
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
