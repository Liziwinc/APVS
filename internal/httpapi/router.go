package httpapi

import (
	"context"
	"log/slog"
	"mime/multipart"
	"net/http"

	"apvs/internal/domain"
	"apvs/internal/service"
)

// BatchUploader accepts a multipart upload and queues a batch.
type BatchUploader interface {
	Upload(ctx context.Context, reader *multipart.Reader) (service.BatchResult, error)
}

// TaskLister returns tasks, optionally filtered by batch and paginated.
type TaskLister interface {
	List(ctx context.Context, batchID string, limit, offset int) ([]domain.Task, error)
}

// ImageResolver returns the on-disk path of an input or output image.
type ImageResolver interface {
	ResolveImage(ctx context.Context, kind, taskID string) (string, error)
}

// Dependencies contains the collaborators required by the HTTP API.
type Dependencies struct {
	Logger               *slog.Logger
	DB                   Pinger
	Uploader             BatchUploader
	Tasks                TaskLister
	Images               ImageResolver
	CORSAllowedOrigins   []string
	MaxUploadBytes       int64
	MaxFilesPerBatch     int
	MaxBatchBytes        int64
	MaxConcurrentUploads int
}

// API owns HTTP handlers and their dependencies.
type API struct {
	logger           *slog.Logger
	db               Pinger
	uploader         BatchUploader
	tasks            TaskLister
	images           ImageResolver
	maxUploadBytes   int64
	maxFilesPerBatch int
	maxBatchBytes    int64
	uploadSem        chan struct{}
}

// NewRouter builds the HTTP handler with middleware.
func NewRouter(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	api := &API{
		logger:           logger,
		db:               deps.DB,
		uploader:         deps.Uploader,
		tasks:            deps.Tasks,
		images:           deps.Images,
		maxUploadBytes:   deps.MaxUploadBytes,
		maxFilesPerBatch: deps.MaxFilesPerBatch,
		maxBatchBytes:    deps.MaxBatchBytes,
	}
	if deps.MaxConcurrentUploads > 0 {
		api.uploadSem = make(chan struct{}, deps.MaxConcurrentUploads)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", api.health)
	mux.HandleFunc("POST /api/upload", api.upload)
	mux.HandleFunc("GET /api/tasks", api.listTasks)
	mux.HandleFunc("GET /api/images/{type}/{task_id}", api.getImage)

	return requestIDMiddleware(
		loggingMiddleware(logger,
			recoverMiddleware(logger,
				corsMiddleware(deps.CORSAllowedOrigins,
					jsonNotFoundFallback(mux, logger),
				),
			),
		),
	)
}
