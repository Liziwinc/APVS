package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"apvs/internal/broker/rabbitmq"
	"apvs/internal/config"
	"apvs/internal/httpapi"
	"apvs/internal/repository/sqlite"
	"apvs/internal/service"
	"apvs/internal/storage"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := newLogger(cfg.LogLevel)
	logger.Info("configuration loaded",
		"http_addr", cfg.HTTPAddr,
		"log_level", cfg.LogLevel.String(),
		"shutdown_timeout", cfg.ShutdownTimeout.String(),
		"data_dir", cfg.DataDir,
		"db_path", cfg.DBPath,
		"max_upload_bytes", cfg.MaxUploadBytes,
		"max_files_per_batch", cfg.MaxFilesPerBatch,
		"max_batch_bytes", cfg.MaxBatchBytes,
		"max_concurrent_uploads", cfg.MaxConcurrentUploads,
		"rabbitmq_result_prefetch", cfg.RabbitMQResultPrefetch,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close sqlite", "error", err)
		}
	}()

	if err := db.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate sqlite: %w", err)
	}
	logger.Info("database ready", "path", cfg.DBPath)

	store, err := storage.New(cfg.DataDir, cfg.MaxUploadBytes)
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}
	logger.Info("storage ready", "root", store.Root())

	tasks := sqlite.NewTaskRepository(db)

	connector := rabbitmq.NewConnector(cfg.RabbitMQURL)
	defer func() {
		if err := connector.Close(); err != nil {
			logger.Error("close rabbitmq connection", "error", err)
		}
	}()

	// The API must start even if RabbitMQ is briefly unavailable: the consumer
	// reconnects with backoff, and uploads surface broker errors as 503.
	topologyCtx, cancelTopology := context.WithTimeout(ctx, 5*time.Second)
	if err := connector.EnsureTopology(topologyCtx); err != nil {
		logger.Warn("rabbitmq not ready, will retry", "error", err)
	} else {
		logger.Info("rabbitmq ready")
	}
	cancelTopology()

	publisher := rabbitmq.NewPublisher(connector)
	defer func() {
		if err := publisher.Close(); err != nil {
			logger.Error("close rabbitmq publisher", "error", err)
		}
	}()

	batchService, err := service.NewBatchService(tasks, store, publisher, logger, cfg.MaxFilesPerBatch, cfg.MaxBatchBytes)
	if err != nil {
		return fmt.Errorf("init batch service: %w", err)
	}
	taskService := service.NewTaskService(tasks, store)

	applier := service.NewResultApplier(tasks, logger)
	consumer := rabbitmq.NewConsumer(connector, applier.HandleResult, logger, rabbitmq.ConsumerOptions{
		Prefetch:    cfg.RabbitMQResultPrefetch,
		ConsumerTag: "apvs-api-results",
	})

	// The consumer keeps running while HTTP drains on shutdown, then is stopped
	// explicitly. Detaching from the signal context avoids dropping in-flight
	// results before the HTTP server has finished.
	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	defer stopConsumer()

	consumerDone := make(chan error, 1)
	go func() {
		consumerDone <- consumer.Run(consumerCtx)
	}()

	handler := httpapi.NewRouter(httpapi.Dependencies{
		Logger:               logger,
		DB:                   db,
		Uploader:             batchService,
		Tasks:                taskService,
		Images:               taskService,
		CORSAllowedOrigins:   cfg.CORSAllowedOrigins,
		MaxUploadBytes:       cfg.MaxUploadBytes,
		MaxFilesPerBatch:     cfg.MaxFilesPerBatch,
		MaxBatchBytes:        cfg.MaxBatchBytes,
		MaxConcurrentUploads: cfg.MaxConcurrentUploads,
	})
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("http server starting", "addr", cfg.HTTPAddr)
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- fmt.Errorf("listen and serve: %w", err)
			return
		}
		serveErr <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-serveErr:
		if err != nil {
			return err
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	if err := <-serveErr; err != nil {
		return err
	}

	stopConsumer()
	select {
	case err := <-consumerDone:
		if err != nil {
			logger.Error("result consumer stopped with error", "error", err)
		}
	case <-shutdownCtx.Done():
		logger.Warn("result consumer shutdown timed out")
	}

	logger.Info("http server stopped")
	return nil
}

func newLogger(level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
				return slog.Time(slog.TimeKey, attr.Value.Time().UTC())
			}
			return attr
		},
	})
	return slog.New(handler)
}
