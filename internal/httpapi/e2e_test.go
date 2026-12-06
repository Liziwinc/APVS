package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"apvs/internal/broker/rabbitmq"
	"apvs/internal/domain"
	"apvs/internal/repository/sqlite"
	"apvs/internal/service"
	"apvs/internal/storage"
)

type recordingPublisher struct {
	messages []rabbitmq.TaskMessage
}

func (p *recordingPublisher) PublishTask(_ context.Context, msg rabbitmq.TaskMessage) error {
	p.messages = append(p.messages, msg)
	return nil
}

func encodeTestJPEG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("jpeg.Encode() error = %v", err)
	}
	return buf.Bytes()
}

func TestEndToEnd_UploadListAndImages(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dataDir := t.TempDir()

	db, err := sqlite.Open(ctx, filepath.Join(dataDir, "db.sqlite"))
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close() error = %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}

	store, err := storage.New(dataDir, 1<<20)
	if err != nil {
		t.Fatalf("storage.New() error = %v", err)
	}

	repo := sqlite.NewTaskRepository(db)
	publisher := &recordingPublisher{}

	batchService, err := service.NewBatchService(repo, store, publisher, discardLogger(), 10, 1<<20)
	if err != nil {
		t.Fatalf("NewBatchService() error = %v", err)
	}
	taskService := service.NewTaskService(repo, store)

	router := NewRouter(Dependencies{
		Logger:           discardLogger(),
		DB:               db,
		Uploader:         batchService,
		Tasks:            taskService,
		Images:           taskService,
		MaxUploadBytes:   1 << 20,
		MaxFilesPerBatch: 10,
	})

	jpegBytes := encodeTestJPEG(t)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("filter", "grayscale"); err != nil {
		t.Fatalf("WriteField() error = %v", err)
	}
	part, err := writer.CreateFormFile("files", "cat.jpg")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write(jpegBytes); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	uploadReq := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	uploadReq.Header.Set("Content-Type", writer.FormDataContentType())
	uploadRec := httptest.NewRecorder()
	router.ServeHTTP(uploadRec, uploadReq)

	if uploadRec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want %d; body = %s", uploadRec.Code, http.StatusOK, uploadRec.Body.String())
	}

	var uploaded uploadResponse
	if err := json.Unmarshal(uploadRec.Body.Bytes(), &uploaded); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if uploaded.Count != 1 || uploaded.BatchID == "" {
		t.Fatalf("upload response = %+v", uploaded)
	}
	if len(publisher.messages) != 1 {
		t.Fatalf("published = %d, want 1", len(publisher.messages))
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/tasks?batch_id="+uploaded.BatchID, nil)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("tasks status = %d, want %d", listRec.Code, http.StatusOK)
	}

	var tasks []taskResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("decode tasks response: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("len(tasks) = %d, want 1", len(tasks))
	}

	task := tasks[0]
	if task.Status != domain.StatusPending {
		t.Fatalf("status = %q, want %q", task.Status, domain.StatusPending)
	}
	if task.Filename != "cat.jpg" || task.Filter != domain.FilterGrayscale {
		t.Fatalf("task = %+v", task)
	}
	if task.WorkerID != nil || task.DurationMS != nil || task.Error != nil {
		t.Fatalf("pending task has non-nil result fields: %+v", task)
	}
	if publisher.messages[0].TaskID != task.TaskID {
		t.Fatalf("published task ID = %q, want %q", publisher.messages[0].TaskID, task.TaskID)
	}

	inputReq := httptest.NewRequest(http.MethodGet, "/api/images/input/"+task.TaskID, nil)
	inputRec := httptest.NewRecorder()
	router.ServeHTTP(inputRec, inputReq)

	if inputRec.Code != http.StatusOK {
		t.Fatalf("input image status = %d, want %d", inputRec.Code, http.StatusOK)
	}
	if !bytes.Equal(inputRec.Body.Bytes(), jpegBytes) {
		t.Fatal("input image body differs from uploaded file")
	}
	if got := inputRec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("input Content-Type = %q, want image/jpeg", got)
	}

	outputReq := httptest.NewRequest(http.MethodGet, "/api/images/output/"+task.TaskID, nil)
	outputRec := httptest.NewRecorder()
	router.ServeHTTP(outputRec, outputReq)

	if outputRec.Code != http.StatusNotFound {
		t.Fatalf("pending output status = %d, want %d", outputRec.Code, http.StatusNotFound)
	}

	workerID := "cpp-worker-1"
	updated, err := repo.ApplyResult(ctx, domain.Result{
		TaskID:     task.TaskID,
		Status:     domain.StatusDone,
		WorkerID:   workerID,
		DurationMS: 38,
	})
	if err != nil {
		t.Fatalf("ApplyResult() error = %v", err)
	}
	if !updated {
		t.Fatal("ApplyResult() updated = false, want true")
	}

	outputPath, err := store.OutputPath(task.TaskID)
	if err != nil {
		t.Fatalf("OutputPath() error = %v", err)
	}
	if err := os.WriteFile(outputPath, jpegBytes, 0o644); err != nil {
		t.Fatalf("write output image: %v", err)
	}

	listRec = httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)

	tasks = nil
	if err := json.Unmarshal(listRec.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("decode tasks response: %v", err)
	}
	if tasks[0].Status != domain.StatusDone {
		t.Fatalf("status = %q, want %q", tasks[0].Status, domain.StatusDone)
	}
	if tasks[0].WorkerID == nil || *tasks[0].WorkerID != workerID || tasks[0].DurationMS == nil || *tasks[0].DurationMS != 38 {
		t.Fatalf("done task = %+v", tasks[0])
	}

	outputRec = httptest.NewRecorder()
	router.ServeHTTP(outputRec, outputReq)

	if outputRec.Code != http.StatusOK {
		t.Fatalf("done output status = %d, want %d", outputRec.Code, http.StatusOK)
	}
	if !bytes.Equal(outputRec.Body.Bytes(), jpegBytes) {
		t.Fatal("output image body differs from written file")
	}
}

func TestEndToEnd_UnknownTaskIsNotFound(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dataDir := t.TempDir()

	db, err := sqlite.Open(ctx, filepath.Join(dataDir, "db.sqlite"))
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close() error = %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}

	store, err := storage.New(dataDir, 1<<20)
	if err != nil {
		t.Fatalf("storage.New() error = %v", err)
	}

	repo := sqlite.NewTaskRepository(db)
	taskService := service.NewTaskService(repo, store)
	router := NewRouter(Dependencies{Logger: discardLogger(), Images: taskService})

	req := httptest.NewRequest(http.MethodGet, "/api/images/input/0123456789abcdef", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
