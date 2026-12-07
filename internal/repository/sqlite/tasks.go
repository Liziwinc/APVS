package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"apvs/internal/domain"
)

const taskColumns = `task_id, batch_id, filename, filter, status, worker_id, duration_ms, error, created_at, updated_at`

// storedTimeLayout is RFC3339 in UTC with fixed-width nanoseconds so string
// ordering matches chronological ordering.
const storedTimeLayout = "2006-01-02T15:04:05.000000000Z07:00"

// TaskRepository stores tasks in SQLite.
type TaskRepository struct {
	conn *sql.DB
}

// NewTaskRepository creates a repository backed by db.
func NewTaskRepository(db *DB) *TaskRepository {
	return &TaskRepository{conn: db.conn}
}

// CreateBatch inserts all tasks in one transaction.
func (r *TaskRepository) CreateBatch(ctx context.Context, tasks []domain.Task) error {
	if len(tasks) == 0 {
		return nil
	}

	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin batch transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO tasks (`+taskColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare insert task: %w", err)
	}
	defer func() {
		_ = stmt.Close()
	}()

	now := time.Now().UTC()
	for _, task := range tasks {
		createdAt := task.CreatedAt
		if createdAt.IsZero() {
			createdAt = now
		}
		updatedAt := task.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = createdAt
		}

		if _, err := stmt.ExecContext(ctx,
			task.ID,
			task.BatchID,
			task.Filename,
			string(task.Filter),
			string(task.Status),
			task.WorkerID,
			task.DurationMS,
			task.Error,
			formatStoredTime(createdAt),
			formatStoredTime(updatedAt),
		); err != nil {
			return fmt.Errorf("insert task %s: %w", task.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit batch transaction: %w", err)
	}
	return nil
}

// Get returns a task by ID.
func (r *TaskRepository) Get(ctx context.Context, taskID string) (*domain.Task, error) {
	row := r.conn.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE task_id = ?`, taskID)

	task, err := scanTask(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get task %s: %w", taskID, domain.ErrTaskNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("get task %s: %w", taskID, err)
	}
	return task, nil
}

// List returns tasks ordered by creation time, optionally filtered by batch.
// A positive limit enables pagination; offset is ignored when limit is 0.
func (r *TaskRepository) List(ctx context.Context, batchID string, limit, offset int) ([]domain.Task, error) {
	query := `SELECT ` + taskColumns + ` FROM tasks`
	args := make([]any, 0, 3)
	if batchID != "" {
		query += ` WHERE batch_id = ?`
		args = append(args, batchID)
	}
	query += ` ORDER BY created_at ASC, task_id ASC`
	if limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	} else if offset > 0 {
		query += ` LIMIT -1 OFFSET ?`
		args = append(args, offset)
	}

	rows, err := r.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	tasks := make([]domain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, *task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}

	return tasks, nil
}

// ApplyResult updates a pending task with a worker result. It returns false
// when the task is already terminal or does not exist.
func (r *TaskRepository) ApplyResult(ctx context.Context, result domain.Result) (bool, error) {
	if result.Status != domain.StatusDone && result.Status != domain.StatusFailed {
		return false, fmt.Errorf("apply result %s: %w: %q", result.TaskID, domain.ErrInvalidStatus, result.Status)
	}

	res, err := r.conn.ExecContext(ctx, `
		UPDATE tasks
		SET status = ?, worker_id = ?, duration_ms = ?, error = ?, updated_at = ?
		WHERE task_id = ? AND status = ?`,
		string(result.Status),
		result.WorkerID,
		result.DurationMS,
		result.Error,
		formatStoredTime(time.Now().UTC()),
		result.TaskID,
		string(domain.StatusPending),
	)
	if err != nil {
		return false, fmt.Errorf("apply result %s: %w", result.TaskID, err)
	}

	updated, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected for result %s: %w", result.TaskID, err)
	}
	return updated > 0, nil
}

// MarkFailed marks a pending task as failed with the given error text. It is
// used when a task cannot be published to the queue.
func (r *TaskRepository) MarkFailed(ctx context.Context, taskID, errorText string) error {
	_, err := r.conn.ExecContext(ctx, `
		UPDATE tasks
		SET status = ?, error = ?, updated_at = ?
		WHERE task_id = ? AND status = ?`,
		string(domain.StatusFailed),
		errorText,
		formatStoredTime(time.Now().UTC()),
		taskID,
		string(domain.StatusPending),
	)
	if err != nil {
		return fmt.Errorf("mark task %s failed: %w", taskID, err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner rowScanner) (*domain.Task, error) {
	var (
		task       domain.Task
		filter     string
		status     string
		workerID   sql.NullString
		durationMS sql.NullInt64
		errorText  sql.NullString
		createdAt  string
		updatedAt  string
	)

	if err := scanner.Scan(
		&task.ID,
		&task.BatchID,
		&task.Filename,
		&filter,
		&status,
		&workerID,
		&durationMS,
		&errorText,
		&createdAt,
		&updatedAt,
	); err != nil {
		return nil, err
	}

	task.Filter = domain.Filter(filter)
	task.Status = domain.Status(status)
	if workerID.Valid {
		task.WorkerID = &workerID.String
	}
	if durationMS.Valid {
		task.DurationMS = &durationMS.Int64
	}
	if errorText.Valid {
		task.Error = &errorText.String
	}

	parsedCreatedAt, err := time.Parse(storedTimeLayout, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	parsedUpdatedAt, err := time.Parse(storedTimeLayout, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	task.CreatedAt = parsedCreatedAt
	task.UpdatedAt = parsedUpdatedAt

	return &task, nil
}

func formatStoredTime(t time.Time) string {
	return t.UTC().Format(storedTimeLayout)
}
