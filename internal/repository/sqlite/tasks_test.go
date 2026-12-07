package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"apvs/internal/domain"
)

const (
	taskIDOne   = "aaaaaaaaaaaaaaaa"
	taskIDTwo   = "bbbbbbbbbbbbbbbb"
	taskIDThree = "cccccccccccccccc"
)

func newTestRepository(t *testing.T) *TaskRepository {
	t.Helper()

	db := newTestDB(t)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return NewTaskRepository(db)
}

func testTasks() []domain.Task {
	createdAt := time.Date(2026, 12, 5, 10, 0, 0, 123456789, time.UTC)

	return []domain.Task{
		{
			ID:        taskIDOne,
			BatchID:   "b-2026-12-05-01",
			Filename:  "cat.jpg",
			Filter:    domain.FilterGrayscale,
			Status:    domain.StatusPending,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		},
		{
			ID:        taskIDTwo,
			BatchID:   "b-2026-12-05-01",
			Filename:  "dog.png",
			Filter:    domain.FilterInvert,
			Status:    domain.StatusPending,
			CreatedAt: createdAt.Add(time.Second),
			UpdatedAt: createdAt.Add(time.Second),
		},
		{
			ID:        taskIDThree,
			BatchID:   "b-2026-12-05-02",
			Filename:  "bird.jpg",
			Filter:    domain.FilterBlur,
			Status:    domain.StatusPending,
			CreatedAt: createdAt.Add(2 * time.Second),
			UpdatedAt: createdAt.Add(2 * time.Second),
		},
	}
}

func TestTaskRepository_CreateBatchAndGet(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	tasks := testTasks()

	if err := repo.CreateBatch(ctx, tasks); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	got, err := repo.Get(ctx, taskIDOne)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if got.ID != taskIDOne {
		t.Fatalf("ID = %q, want %q", got.ID, taskIDOne)
	}
	if got.BatchID != tasks[0].BatchID {
		t.Fatalf("BatchID = %q, want %q", got.BatchID, tasks[0].BatchID)
	}
	if got.Filename != tasks[0].Filename {
		t.Fatalf("Filename = %q, want %q", got.Filename, tasks[0].Filename)
	}
	if got.Filter != tasks[0].Filter {
		t.Fatalf("Filter = %q, want %q", got.Filter, tasks[0].Filter)
	}
	if got.Status != domain.StatusPending {
		t.Fatalf("Status = %q, want %q", got.Status, domain.StatusPending)
	}
	if got.WorkerID != nil {
		t.Fatalf("WorkerID = %v, want nil", *got.WorkerID)
	}
	if got.DurationMS != nil {
		t.Fatalf("DurationMS = %v, want nil", *got.DurationMS)
	}
	if got.Error != nil {
		t.Fatalf("Error = %v, want nil", *got.Error)
	}
	if !got.CreatedAt.Equal(tasks[0].CreatedAt) {
		t.Fatalf("CreatedAt = %v, want %v", got.CreatedAt, tasks[0].CreatedAt)
	}
}

func TestTaskRepository_List(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	if err := repo.CreateBatch(ctx, testTasks()); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	all, err := repo.List(ctx, "", 0, 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len(all) = %d, want 3", len(all))
	}
	if all[0].ID != taskIDOne || all[1].ID != taskIDTwo || all[2].ID != taskIDThree {
		t.Fatalf("unexpected order: %s, %s, %s", all[0].ID, all[1].ID, all[2].ID)
	}

	batch, err := repo.List(ctx, "b-2026-12-05-01", 0, 0)
	if err != nil {
		t.Fatalf("List(batch) error = %v", err)
	}
	if len(batch) != 2 {
		t.Fatalf("len(batch) = %d, want 2", len(batch))
	}
	for _, task := range batch {
		if task.BatchID != "b-2026-12-05-01" {
			t.Fatalf("BatchID = %q, want %q", task.BatchID, "b-2026-12-05-01")
		}
	}
}

func TestTaskRepository_List_EmptyReturnsEmptySlice(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	tasks, err := repo.List(context.Background(), "", 0, 0)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if tasks == nil {
		t.Fatal("List() = nil, want empty slice")
	}
	if len(tasks) != 0 {
		t.Fatalf("len(tasks) = %d, want 0", len(tasks))
	}
}

func TestTaskRepository_Get_NotFound(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	_, err := repo.Get(context.Background(), taskIDOne)
	if !errors.Is(err, domain.ErrTaskNotFound) {
		t.Fatalf("Get() error = %v, want domain.ErrTaskNotFound", err)
	}
}

func TestTaskRepository_ApplyResult(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	tasks := testTasks()
	if err := repo.CreateBatch(ctx, tasks); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	result := domain.Result{
		TaskID:     taskIDOne,
		Status:     domain.StatusDone,
		WorkerID:   "cpp-worker-1",
		DurationMS: 38,
	}

	updated, err := repo.ApplyResult(ctx, result)
	if err != nil {
		t.Fatalf("ApplyResult() error = %v", err)
	}
	if !updated {
		t.Fatal("ApplyResult() updated = false, want true")
	}

	got, err := repo.Get(ctx, taskIDOne)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Status != domain.StatusDone {
		t.Fatalf("Status = %q, want %q", got.Status, domain.StatusDone)
	}
	if got.WorkerID == nil || *got.WorkerID != result.WorkerID {
		t.Fatalf("WorkerID = %v, want %q", got.WorkerID, result.WorkerID)
	}
	if got.DurationMS == nil || *got.DurationMS != result.DurationMS {
		t.Fatalf("DurationMS = %v, want %d", got.DurationMS, result.DurationMS)
	}
	if got.Error != nil {
		t.Fatalf("Error = %v, want nil", *got.Error)
	}
}

func TestTaskRepository_ApplyResult_Failed(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	if err := repo.CreateBatch(ctx, testTasks()); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	errorText := "decode failed"
	result := domain.Result{
		TaskID:     taskIDTwo,
		Status:     domain.StatusFailed,
		WorkerID:   "cpp-worker-2",
		DurationMS: 5,
		Error:      &errorText,
	}

	updated, err := repo.ApplyResult(ctx, result)
	if err != nil {
		t.Fatalf("ApplyResult() error = %v", err)
	}
	if !updated {
		t.Fatal("ApplyResult() updated = false, want true")
	}

	got, err := repo.Get(ctx, taskIDTwo)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Status != domain.StatusFailed {
		t.Fatalf("Status = %q, want %q", got.Status, domain.StatusFailed)
	}
	if got.Error == nil || *got.Error != errorText {
		t.Fatalf("Error = %v, want %q", got.Error, errorText)
	}
}

func TestTaskRepository_ApplyResult_DuplicateIsIgnored(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	if err := repo.CreateBatch(ctx, testTasks()); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	first := domain.Result{
		TaskID:     taskIDOne,
		Status:     domain.StatusDone,
		WorkerID:   "cpp-worker-1",
		DurationMS: 38,
	}
	if _, err := repo.ApplyResult(ctx, first); err != nil {
		t.Fatalf("first ApplyResult() error = %v", err)
	}

	second := domain.Result{
		TaskID:     taskIDOne,
		Status:     domain.StatusFailed,
		WorkerID:   "cpp-worker-2",
		DurationMS: 10,
	}

	updated, err := repo.ApplyResult(ctx, second)
	if err != nil {
		t.Fatalf("second ApplyResult() error = %v", err)
	}
	if updated {
		t.Fatal("second ApplyResult() updated = true, want false")
	}

	got, err := repo.Get(ctx, taskIDOne)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Status != domain.StatusDone {
		t.Fatalf("Status = %q, want %q", got.Status, domain.StatusDone)
	}
}

func TestTaskRepository_ApplyResult_UnknownTask(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	updated, err := repo.ApplyResult(context.Background(), domain.Result{
		TaskID:     taskIDOne,
		Status:     domain.StatusDone,
		WorkerID:   "cpp-worker-1",
		DurationMS: 1,
	})
	if err != nil {
		t.Fatalf("ApplyResult() error = %v", err)
	}
	if updated {
		t.Fatal("ApplyResult() updated = true, want false")
	}
}

func TestTaskRepository_ApplyResult_InvalidStatus(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	_, err := repo.ApplyResult(context.Background(), domain.Result{
		TaskID:   taskIDOne,
		Status:   domain.StatusPending,
		WorkerID: "cpp-worker-1",
	})
	if !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("ApplyResult() error = %v, want domain.ErrInvalidStatus", err)
	}
}

func TestTaskRepository_MarkFailed(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	if err := repo.CreateBatch(ctx, testTasks()); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	if err := repo.MarkFailed(ctx, taskIDOne, "publish failed"); err != nil {
		t.Fatalf("MarkFailed() error = %v", err)
	}

	got, err := repo.Get(ctx, taskIDOne)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Status != domain.StatusFailed {
		t.Fatalf("Status = %q, want %q", got.Status, domain.StatusFailed)
	}
	if got.Error == nil || *got.Error != "publish failed" {
		t.Fatalf("Error = %v, want %q", got.Error, "publish failed")
	}

	// A terminal task must not be overwritten.
	if err := repo.MarkFailed(ctx, taskIDOne, "second failure"); err != nil {
		t.Fatalf("second MarkFailed() error = %v", err)
	}
	got, err = repo.Get(ctx, taskIDOne)
	if err != nil {
		t.Fatalf("Get() after second MarkFailed error = %v", err)
	}
	if got.Error == nil || *got.Error != "publish failed" {
		t.Fatalf("Error after second call = %v, want original text", got.Error)
	}
}

func TestTaskRepository_MarkFailed_UnknownTask(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	if err := repo.MarkFailed(context.Background(), taskIDOne, "publish failed"); err != nil {
		t.Fatalf("MarkFailed() error = %v", err)
	}
}

func TestTaskRepository_CreateBatch_Empty(t *testing.T) {
	t.Parallel()

	repo := newTestRepository(t)

	if err := repo.CreateBatch(context.Background(), nil); err != nil {
		t.Fatalf("CreateBatch(nil) error = %v", err)
	}
}

func TestTaskRepository_List_Pagination(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newTestRepository(t)
	if err := repo.CreateBatch(ctx, testTasks()); err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}

	page, err := repo.List(ctx, "", 1, 1)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(page) != 1 || page[0].ID != taskIDTwo {
		t.Fatalf("page = %+v, want one task %s", page, taskIDTwo)
	}

	batchPage, err := repo.List(ctx, "b-2026-12-05-01", 1, 1)
	if err != nil {
		t.Fatalf("List(batch) error = %v", err)
	}
	if len(batchPage) != 1 || batchPage[0].ID != taskIDTwo {
		t.Fatalf("batch page = %+v, want one task %s", batchPage, taskIDTwo)
	}

	offsetOnly, err := repo.List(ctx, "", 0, 2)
	if err != nil {
		t.Fatalf("List(offset only) error = %v", err)
	}
	if len(offsetOnly) != 1 || offsetOnly[0].ID != taskIDThree {
		t.Fatalf("offset-only page = %+v, want %s", offsetOnly, taskIDThree)
	}
}
