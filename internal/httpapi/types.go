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
}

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
	}
}
