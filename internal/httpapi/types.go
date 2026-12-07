package httpapi

import (
	"apvs/internal/domain"
)

type uploadResponse struct {
	BatchID string `json:"batch_id"`
	Count   int    `json:"count"`
}

type taskResponse struct {
	TaskID     string        `json:"task_id"`
	BatchID    string        `json:"batch_id"`
	Filename   string        `json:"filename"`
	Filter     domain.Filter `json:"filter"`
	Status     domain.Status `json:"status"`
	WorkerID   *string       `json:"worker_id"`
	DurationMS *int64        `json:"duration_ms"`
	Error      *string       `json:"error"`
	CreatedAt  string        `json:"created_at"`
	UpdatedAt  string        `json:"updated_at"`
}

// responseTimeFormat keeps fixed nanosecond precision in JSON, matching the
// storage format so clients can compare timestamps as strings.
const responseTimeFormat = "2006-01-02T15:04:05.000000000Z07:00"

func newTaskResponse(task domain.Task) taskResponse {
	return taskResponse{
		TaskID:     task.ID,
		BatchID:    task.BatchID,
		Filename:   task.Filename,
		Filter:     task.Filter,
		Status:     task.Status,
		WorkerID:   task.WorkerID,
		DurationMS: task.DurationMS,
		Error:      task.Error,
		CreatedAt:  task.CreatedAt.UTC().Format(responseTimeFormat),
		UpdatedAt:  task.UpdatedAt.UTC().Format(responseTimeFormat),
	}
}
