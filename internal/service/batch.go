package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"strings"
	"time"
	"unicode/utf8"

	"apvs/internal/broker/rabbitmq"
	"apvs/internal/domain"
	"apvs/internal/storage"
)

const (
	maxFilterFieldBytes = 1 << 10
	maxFilenameRunes    = 255
	markFailedTimeout   = 5 * time.Second

	errQueueUnavailable = "task was not queued: broker unavailable"
	errOutputPath       = "task was not queued: output path unavailable"
)

// BatchStore persists tasks created for an upload batch.
type BatchStore interface {
	CreateBatch(ctx context.Context, tasks []domain.Task) error
	MarkFailed(ctx context.Context, taskID, errorText string) error
}

// UploadStorage stores uploaded input files and computes output paths.
type UploadStorage interface {
	SaveInput(ctx context.Context, taskID string, reader io.Reader) (string, storage.Format, error)
	OutputPath(taskID string) (string, error)
	RemoveInput(taskID string) error
}

// TaskPublisher queues tasks for C++ workers.
type TaskPublisher interface {
	PublishTask(ctx context.Context, msg rabbitmq.TaskMessage) error
}

// BatchResult is the outcome of a successful upload.
type BatchResult struct {
	BatchID string
	Count   int
}

// BatchService handles an upload batch: saving files, persisting tasks and
// publishing them to the queue.
type BatchService struct {
	store         BatchStore
	storage       UploadStorage
	publisher     TaskPublisher
	logger        *slog.Logger
	maxFiles      int
	maxBatchBytes int64

	now        func() time.Time
	newTaskID  func() (string, error)
	newBatchID func(at time.Time) (string, error)
}

type uploadedFile struct {
	taskID    string
	filename  string
	inputPath string
}

// NewBatchService returns a batch service with the given dependencies.
func NewBatchService(
	store BatchStore,
	files UploadStorage,
	publisher TaskPublisher,
	logger *slog.Logger,
	maxFilesPerBatch int,
	maxBatchBytes int64,
) (*BatchService, error) {
	if store == nil {
		return nil, errors.New("batch store is nil")
	}
	if files == nil {
		return nil, errors.New("upload storage is nil")
	}
	if publisher == nil {
		return nil, errors.New("task publisher is nil")
	}
	if maxFilesPerBatch <= 0 {
		return nil, fmt.Errorf("max files per batch must be positive, got %d", maxFilesPerBatch)
	}
	if maxBatchBytes <= 0 {
		return nil, fmt.Errorf("max batch bytes must be positive, got %d", maxBatchBytes)
	}
	if logger == nil {
		logger = slog.Default()
	}

	return &BatchService{
		store:         store,
		storage:       files,
		publisher:     publisher,
		logger:        logger,
		maxFiles:      maxFilesPerBatch,
		maxBatchBytes: maxBatchBytes,
		now:           func() time.Time { return time.Now().UTC() },
		newTaskID:     generateTaskID,
		newBatchID:    generateBatchID,
	}, nil
}

// Upload streams a multipart form, saves files and queues one task per file.
//
// On validation or persistence failure, already saved input files are removed,
// so a failed request never leaves a partial batch behind.
func (s *BatchService) Upload(ctx context.Context, reader *multipart.Reader) (BatchResult, error) {
	if reader == nil {
		return BatchResult{}, fmt.Errorf("%w: missing multipart reader", ErrInvalidUpload)
	}

	var (
		filter     domain.Filter
		filterSeen bool
		totalBytes int64
		files      []uploadedFile
	)

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			s.rollback(files)
			return BatchResult{}, fmt.Errorf("%w: read multipart: %w", ErrInvalidUpload, err)
		}

		switch part.FormName() {
		case "filter":
			value, err := io.ReadAll(io.LimitReader(part, maxFilterFieldBytes))
			if err != nil {
				s.rollback(files)
				return BatchResult{}, fmt.Errorf("%w: read filter field: %w", ErrInvalidUpload, err)
			}
			parsed, err := domain.ParseFilter(string(value))
			if err != nil {
				s.rollback(files)
				return BatchResult{}, err
			}
			filter = parsed
			filterSeen = true

		case "files":
			// Validating the filter before touching the disk avoids writing a
			// whole invalid batch only to delete it afterwards.
			if !filterSeen {
				if err := part.Close(); err != nil {
					s.logger.Warn("close multipart part", "error", err)
				}
				s.rollback(files)
				return BatchResult{}, ErrFilterOrder
			}
			if len(files) >= s.maxFiles {
				if err := part.Close(); err != nil {
					s.logger.Warn("close multipart part", "error", err)
				}
				s.rollback(files)
				return BatchResult{}, fmt.Errorf("%w: limit %d", ErrTooManyFiles, s.maxFiles)
			}

			file, size, err := s.savePart(ctx, part)
			if err != nil {
				s.rollback(files)
				return BatchResult{}, err
			}
			totalBytes += size
			files = append(files, file)
			if totalBytes > s.maxBatchBytes {
				s.rollback(files)
				return BatchResult{}, fmt.Errorf("%w: limit %d bytes", ErrBatchTooLarge, s.maxBatchBytes)
			}

		default:
			// Unknown fields are ignored; NextPart discards unread data.
		}
	}

	if len(files) == 0 {
		return BatchResult{}, ErrNoFiles
	}

	batchID, err := s.newBatchID(s.now().UTC())
	if err != nil {
		s.rollback(files)
		return BatchResult{}, fmt.Errorf("generate batch id: %w", err)
	}

	now := s.now().UTC()
	tasks := make([]domain.Task, 0, len(files))
	for i, file := range files {
		// Increment by a nanosecond per task so created_at ordering matches the
		// upload order even though the batch is inserted at once.
		createdAt := now.Add(time.Duration(i) * time.Nanosecond)
		tasks = append(tasks, domain.Task{
			ID:        file.taskID,
			BatchID:   batchID,
			Filename:  file.filename,
			Filter:    filter,
			Status:    domain.StatusPending,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		})
	}

	if err := s.store.CreateBatch(ctx, tasks); err != nil {
		s.rollback(files)
		return BatchResult{}, fmt.Errorf("create batch: %w", err)
	}

	failed := s.publish(ctx, tasks, files)
	if failed > 0 {
		return BatchResult{BatchID: batchID, Count: len(tasks)}, fmt.Errorf(
			"%w: %d of %d tasks", ErrPublishFailed, failed, len(tasks),
		)
	}

	s.logger.Info("batch accepted",
		"batch_id", batchID,
		"count", len(tasks),
		"filter", filter,
	)
	return BatchResult{BatchID: batchID, Count: len(tasks)}, nil
}

func (s *BatchService) savePart(ctx context.Context, part *multipart.Part) (uploadedFile, int64, error) {
	taskID, err := s.newTaskID()
	if err != nil {
		return uploadedFile{}, 0, fmt.Errorf("generate task id: %w", err)
	}

	counter := &countingReader{reader: part}
	path, _, err := s.storage.SaveInput(ctx, taskID, counter)
	if err != nil {
		filename := sanitizeFilename(part.FileName())
		switch {
		case errors.Is(err, storage.ErrUnsupportedImage):
			return uploadedFile{}, 0, fmt.Errorf("%w: %s", ErrUnsupportedImage, filename)
		case errors.Is(err, storage.ErrFileTooLarge):
			return uploadedFile{}, 0, fmt.Errorf("%w: %s", ErrFileTooLarge, filename)
		default:
			return uploadedFile{}, 0, fmt.Errorf("save input %s: %w", filename, err)
		}
	}

	return uploadedFile{
		taskID:    taskID,
		filename:  sanitizeFilename(part.FileName()),
		inputPath: path,
	}, counter.n, nil
}

type countingReader struct {
	reader io.Reader
	n      int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.n += int64(n)
	return n, err
}

func (s *BatchService) publish(ctx context.Context, tasks []domain.Task, files []uploadedFile) int {
	failed := 0
	var firstErr error

	for i, task := range tasks {
		if firstErr != nil {
			// Do not retry the broker for every remaining file: one failure is
			// enough to answer 503, and a dead broker must not turn one upload
			// into N dial timeouts. Remaining tasks are still marked failed so
			// they never stay pending forever.
			failed++
			s.markFailed(ctx, task.ID, errQueueUnavailable, fmt.Errorf("not published: %w", firstErr))
			s.removeFailedInput(task.ID)
			continue
		}

		outputPath, err := s.storage.OutputPath(task.ID)
		if err != nil {
			failed++
			s.markFailed(ctx, task.ID, errOutputPath, err)
			s.removeFailedInput(task.ID)
			continue
		}

		msg := rabbitmq.NewTaskMessage(task.ID, task.Filter, files[i].inputPath, outputPath)
		if err := s.publisher.PublishTask(ctx, msg); err != nil {
			failed++
			firstErr = err
			s.markFailed(ctx, task.ID, errQueueUnavailable, err)
			s.removeFailedInput(task.ID)
		}
	}
	return failed
}

// removeFailedInput drops the input file of a task that will never reach a
// worker. The task stays visible as failed in SQLite, but its bytes do not
// linger on the shared volume forever.
func (s *BatchService) removeFailedInput(taskID string) {
	if err := s.storage.RemoveInput(taskID); err != nil {
		s.logger.Error("remove unpublished input", "task_id", taskID, "error", err)
	}
}

// markFailed stores a stable, client-facing reason and logs the internal cause.
func (s *BatchService) markFailed(ctx context.Context, taskID, reason string, cause error) {
	s.logger.Error("publish task failed", "task_id", taskID, "error", cause)

	// Task status is bookkeeping that must not depend on the client connection:
	// detach from request cancellation so a disconnected upload still leaves a
	// terminal state instead of a stuck pending task.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), markFailedTimeout)
	defer cancel()

	if err := s.store.MarkFailed(writeCtx, taskID, reason); err != nil {
		s.logger.Error("mark task failed", "task_id", taskID, "error", err)
	}
}

func (s *BatchService) rollback(files []uploadedFile) {
	for _, file := range files {
		if err := s.storage.RemoveInput(file.taskID); err != nil {
			s.logger.Error("rollback input file", "task_id", file.taskID, "error", err)
		}
	}
}

func generateTaskID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func generateBatchID(at time.Time) (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return fmt.Sprintf("b-%s-%s", at.UTC().Format("2006-01-02"), hex.EncodeToString(buf)), nil
}

func sanitizeFilename(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}

	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)

	if name == "" {
		return "upload"
	}
	if utf8.RuneCountInString(name) > maxFilenameRunes {
		name = string([]rune(name)[:maxFilenameRunes])
	}
	return name
}
