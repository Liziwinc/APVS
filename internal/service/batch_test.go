package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"apvs/internal/broker/rabbitmq"
	"apvs/internal/domain"
	"apvs/internal/storage"
)

type fakeBatchStore struct {
	created   []domain.Task
	createErr error
	failed    map[string]string
	markErr   error
}

func (f *fakeBatchStore) CreateBatch(_ context.Context, tasks []domain.Task) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created = append(f.created, tasks...)
	return nil
}

func (f *fakeBatchStore) MarkFailed(_ context.Context, taskID, errorText string) error {
	if f.failed == nil {
		f.failed = make(map[string]string)
	}
	if f.markErr != nil {
		return f.markErr
	}
	f.failed[taskID] = errorText
	return nil
}

type fakeUploadStorage struct {
	calls     int
	failOn    map[int]error
	saved     []string
	outputErr error
	removed   []string
}

func (f *fakeUploadStorage) SaveInput(_ context.Context, taskID string, reader io.Reader) (string, storage.Format, error) {
	f.calls++
	if err, ok := f.failOn[f.calls]; ok {
		return "", "", err
	}
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return "", "", err
	}
	f.saved = append(f.saved, taskID)
	return "/data/input/" + taskID + ".jpg", storage.FormatJPEG, nil
}

func (f *fakeUploadStorage) OutputPath(taskID string) (string, error) {
	if f.outputErr != nil {
		return "", f.outputErr
	}
	return "/data/output/" + taskID + ".jpg", nil
}

func (f *fakeUploadStorage) RemoveInput(taskID string) error {
	f.removed = append(f.removed, taskID)
	return nil
}

type fakePublisher struct {
	calls     int
	failOn    map[int]error
	published []rabbitmq.TaskMessage
}

func (f *fakePublisher) PublishTask(_ context.Context, msg rabbitmq.TaskMessage) error {
	f.calls++
	if err, ok := f.failOn[f.calls]; ok {
		return err
	}
	f.published = append(f.published, msg)
	return nil
}

type testFile struct {
	name    string
	content string
}

func newMultipartReader(t *testing.T, before, after [][2]string, files []testFile) *multipart.Reader {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	for _, field := range before {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			t.Fatalf("WriteField() error = %v", err)
		}
	}
	for _, file := range files {
		part, err := writer.CreateFormFile("files", file.name)
		if err != nil {
			t.Fatalf("CreateFormFile() error = %v", err)
		}
		if _, err := part.Write([]byte(file.content)); err != nil {
			t.Fatalf("write file part: %v", err)
		}
	}
	for _, field := range after {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			t.Fatalf("WriteField() error = %v", err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	return multipart.NewReader(bytes.NewReader(buf.Bytes()), writer.Boundary())
}

func newTestBatchService(t *testing.T, store BatchStore, files UploadStorage, publisher TaskPublisher, maxFiles int) *BatchService {
	t.Helper()

	svc, err := NewBatchService(store, files, publisher, slog.New(slog.NewTextHandler(io.Discard, nil)), maxFiles, 1<<30)
	if err != nil {
		t.Fatalf("NewBatchService() error = %v", err)
	}

	seq := 0
	svc.now = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }
	svc.newTaskID = func() (string, error) {
		seq++
		return fmt.Sprintf("%016x", seq), nil
	}
	svc.newBatchID = func(time.Time) (string, error) { return "b-test", nil }
	return svc
}

func TestBatchService_Upload_Success(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{}
	publisher := &fakePublisher{}
	svc := newTestBatchService(t, store, files, publisher, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{{name: "cat.jpg", content: "one"}, {name: "dog.png", content: "two"}},
	)

	result, err := svc.Upload(context.Background(), reader)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.BatchID != "b-test" || result.Count != 2 {
		t.Fatalf("result = %+v, want {b-test 2}", result)
	}

	if len(store.created) != 2 {
		t.Fatalf("created tasks = %d, want 2", len(store.created))
	}
	for i, task := range store.created {
		if task.BatchID != "b-test" {
			t.Fatalf("task[%d].BatchID = %q, want %q", i, task.BatchID, "b-test")
		}
		if task.Filter != domain.FilterGrayscale {
			t.Fatalf("task[%d].Filter = %q, want %q", i, task.Filter, domain.FilterGrayscale)
		}
		if task.Status != domain.StatusPending {
			t.Fatalf("task[%d].Status = %q, want %q", i, task.Status, domain.StatusPending)
		}
	}
	if store.created[0].Filename != "cat.jpg" || store.created[1].Filename != "dog.png" {
		t.Fatalf("filenames = %q, %q", store.created[0].Filename, store.created[1].Filename)
	}
	if !store.created[0].CreatedAt.Before(store.created[1].CreatedAt) {
		t.Fatal("created_at must increase within a batch")
	}

	if len(publisher.published) != 2 {
		t.Fatalf("published = %d, want 2", len(publisher.published))
	}
	for i, msg := range publisher.published {
		if msg.TaskID != store.created[i].ID {
			t.Fatalf("published[%d].TaskID = %q, want %q", i, msg.TaskID, store.created[i].ID)
		}
		if msg.Filter != domain.FilterGrayscale {
			t.Fatalf("published[%d].Filter = %q, want %q", i, msg.Filter, domain.FilterGrayscale)
		}
		if msg.InputPath == "" || msg.OutputPath == "" {
			t.Fatalf("published[%d] has empty paths: %+v", i, msg)
		}
	}

	if len(files.saved) != 2 || len(files.removed) != 0 {
		t.Fatalf("saved = %d, removed = %d; want 2, 0", len(files.saved), len(files.removed))
	}
}

func TestBatchService_Upload_RejectsFilesBeforeFilter(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, &fakePublisher{}, 10)

	reader := newMultipartReader(t, nil,
		[][2]string{{"filter", "blur"}},
		[]testFile{{name: "cat.jpg", content: "one"}},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrFilterOrder) {
		t.Fatalf("Upload() error = %v, want ErrFilterOrder", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("created tasks = %d, want 0", len(store.created))
	}
	if files.calls != 0 {
		t.Fatalf("SaveInput() calls = %d, want 0", files.calls)
	}
}

func TestBatchService_Upload_NoFiles(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	svc := newTestBatchService(t, store, &fakeUploadStorage{}, &fakePublisher{}, 10)

	reader := newMultipartReader(t, [][2]string{{"filter", "grayscale"}}, nil, nil)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrNoFiles) {
		t.Fatalf("Upload() error = %v, want ErrNoFiles", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("created tasks = %d, want 0", len(store.created))
	}
}

func TestBatchService_Upload_TooManyFiles(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, &fakePublisher{}, 2)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{
			{name: "a.jpg", content: "a"},
			{name: "b.jpg", content: "b"},
			{name: "c.jpg", content: "c"},
		},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrTooManyFiles) {
		t.Fatalf("Upload() error = %v, want ErrTooManyFiles", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("created tasks = %d, want 0", len(store.created))
	}
	if len(files.removed) != 2 {
		t.Fatalf("removed = %d, want 2", len(files.removed))
	}
}

func TestBatchService_Upload_InvalidFilterRollsBack(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, &fakePublisher{}, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "sepia"}},
		nil,
		[]testFile{{name: "a.jpg", content: "a"}},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, domain.ErrInvalidFilter) {
		t.Fatalf("Upload() error = %v, want domain.ErrInvalidFilter", err)
	}
	if len(files.removed) != 0 {
		t.Fatalf("removed = %d, want 0 (filter rejected before files)", len(files.removed))
	}
	if len(store.created) != 0 {
		t.Fatalf("created tasks = %d, want 0", len(store.created))
	}
}

func TestBatchService_Upload_UnsupportedImageRollsBackPrevious(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{failOn: map[int]error{2: storage.ErrUnsupportedImage}}
	svc := newTestBatchService(t, store, files, &fakePublisher{}, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{{name: "ok.jpg", content: "a"}, {name: "bad.jpg", content: "b"}},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrUnsupportedImage) {
		t.Fatalf("Upload() error = %v, want ErrUnsupportedImage", err)
	}
	if len(files.removed) != 1 {
		t.Fatalf("removed = %d, want 1", len(files.removed))
	}
}

func TestBatchService_Upload_FileTooLarge(t *testing.T) {
	t.Parallel()

	files := &fakeUploadStorage{failOn: map[int]error{1: storage.ErrFileTooLarge}}
	svc := newTestBatchService(t, &fakeBatchStore{}, files, &fakePublisher{}, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{{name: "big.jpg", content: "a"}},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("Upload() error = %v, want ErrFileTooLarge", err)
	}
	if len(files.removed) != 0 {
		t.Fatalf("removed = %d, want 0", len(files.removed))
	}
}

func TestBatchService_Upload_CreateBatchErrorRollsBack(t *testing.T) {
	t.Parallel()

	createErr := errors.New("database is locked")
	store := &fakeBatchStore{createErr: createErr}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, &fakePublisher{}, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "invert"}},
		nil,
		[]testFile{{name: "a.jpg", content: "a"}, {name: "b.jpg", content: "b"}},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, createErr) {
		t.Fatalf("Upload() error = %v, want %v", err, createErr)
	}
	if len(files.removed) != 2 {
		t.Fatalf("removed = %d, want 2", len(files.removed))
	}
}

func TestBatchService_Upload_PublishFailureMarksTask(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	publisher := &fakePublisher{failOn: map[int]error{2: errors.New("channel closed")}}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, publisher, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{{name: "a.jpg", content: "a"}, {name: "b.jpg", content: "b"}},
	)

	result, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrPublishFailed) {
		t.Fatalf("Upload() error = %v, want ErrPublishFailed", err)
	}
	if result.BatchID != "b-test" || result.Count != 2 {
		t.Fatalf("result = %+v, want {b-test 2}", result)
	}
	if len(store.failed) != 1 {
		t.Fatalf("failed tasks = %d, want 1", len(store.failed))
	}
	if _, ok := store.failed[store.created[1].ID]; !ok {
		t.Fatalf("failed tasks = %v, want task %s", store.failed, store.created[1].ID)
	}
	if len(files.removed) != 1 || files.removed[0] != store.created[1].ID {
		t.Fatalf("removed inputs = %v, want [%s]", files.removed, store.created[1].ID)
	}
}

func TestBatchService_Upload_PublishFailureShortCircuitsRemaining(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	publisher := &fakePublisher{failOn: map[int]error{1: errors.New("connection refused")}}
	files := &fakeUploadStorage{}
	svc := newTestBatchService(t, store, files, publisher, 10)

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{
			{name: "a.jpg", content: "a"},
			{name: "b.jpg", content: "b"},
			{name: "c.jpg", content: "c"},
		},
	)

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrPublishFailed) {
		t.Fatalf("Upload() error = %v, want ErrPublishFailed", err)
	}
	if publisher.calls != 1 {
		t.Fatalf("publish calls = %d, want 1 (short-circuit)", publisher.calls)
	}
	if len(store.failed) != 3 {
		t.Fatalf("failed tasks = %d, want 3", len(store.failed))
	}
	for _, task := range store.created {
		if _, ok := store.failed[task.ID]; !ok {
			t.Fatalf("task %s was not marked failed", task.ID)
		}
	}
	if len(files.removed) != 3 {
		t.Fatalf("removed inputs = %d, want 3", len(files.removed))
	}
}

func TestBatchService_Upload_MalformedMultipart(t *testing.T) {
	t.Parallel()

	svc := newTestBatchService(t, &fakeBatchStore{}, &fakeUploadStorage{}, &fakePublisher{}, 10)

	reader := multipart.NewReader(strings.NewReader("--boundary\r\nBadHeader\r\n\r\nbody"), "boundary")

	_, err := svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("Upload() error = %v, want ErrInvalidUpload", err)
	}
}

func TestBatchService_Upload_NilReader(t *testing.T) {
	t.Parallel()

	svc := newTestBatchService(t, &fakeBatchStore{}, &fakeUploadStorage{}, &fakePublisher{}, 10)

	_, err := svc.Upload(context.Background(), nil)
	if !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("Upload() error = %v, want ErrInvalidUpload", err)
	}
}

func TestBatchService_Upload_IgnoresUnknownFields(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	svc := newTestBatchService(t, store, &fakeUploadStorage{}, &fakePublisher{}, 10)

	reader := newMultipartReader(t,
		[][2]string{{"comment", "ignored"}, {"filter", "invert"}},
		nil,
		[]testFile{{name: "a.jpg", content: "a"}},
	)

	result, err := svc.Upload(context.Background(), reader)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Count != 1 {
		t.Fatalf("Count = %d, want 1", result.Count)
	}
}

func TestBatchService_Upload_RejectsOversizedBatch(t *testing.T) {
	t.Parallel()

	store := &fakeBatchStore{}
	files := &fakeUploadStorage{}
	svc, err := NewBatchService(store, files, &fakePublisher{}, nil, 10, 10)
	if err != nil {
		t.Fatalf("NewBatchService() error = %v", err)
	}
	seq := 0
	svc.newTaskID = func() (string, error) {
		seq++
		return fmt.Sprintf("%016x", seq), nil
	}
	svc.newBatchID = func(time.Time) (string, error) { return "b-test", nil }

	reader := newMultipartReader(t,
		[][2]string{{"filter", "grayscale"}},
		nil,
		[]testFile{
			{name: "a.jpg", content: "0123456789"},
			{name: "b.jpg", content: "0123456789"},
		},
	)

	_, err = svc.Upload(context.Background(), reader)
	if !errors.Is(err, ErrBatchTooLarge) {
		t.Fatalf("Upload() error = %v, want ErrBatchTooLarge", err)
	}
	if len(files.removed) != 2 {
		t.Fatalf("removed = %d, want 2", len(files.removed))
	}
	if len(store.created) != 0 {
		t.Fatalf("created tasks = %d, want 0", len(store.created))
	}
}

func TestNewBatchService_RejectsInvalidMaxFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		maxFiles      int
		maxBatchBytes int64
	}{
		{name: "zero files", maxFiles: 0, maxBatchBytes: 1 << 20},
		{name: "negative files", maxFiles: -1, maxBatchBytes: 1 << 20},
		{name: "zero batch bytes", maxFiles: 1, maxBatchBytes: 0},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewBatchService(&fakeBatchStore{}, &fakeUploadStorage{}, &fakePublisher{}, nil, tt.maxFiles, tt.maxBatchBytes)
			if err == nil {
				t.Fatal("NewBatchService() error = nil, want error")
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "cat.jpg", want: "cat.jpg"},
		{name: "unix path", in: "../../etc/passwd", want: "passwd"},
		{name: "windows path", in: `C:\temp\cat.jpg`, want: "cat.jpg"},
		{name: "control chars", in: "cat\x00.jpg", want: "cat.jpg"},
		{name: "empty", in: "   ", want: "upload"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := sanitizeFilename(tt.in); got != tt.want {
				t.Fatalf("sanitizeFilename(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
