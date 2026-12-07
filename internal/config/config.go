package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	envHTTPAddr               = "HTTP_ADDR"
	envLogLevel               = "LOG_LEVEL"
	envShutdownTimeout        = "SHUTDOWN_TIMEOUT"
	envDataDir                = "DATA_DIR"
	envDBPath                 = "DB_PATH"
	envMaxUploadBytes         = "MAX_UPLOAD_BYTES"
	envMaxFilesPerBatch       = "MAX_FILES_PER_BATCH"
	envMaxBatchBytes          = "MAX_BATCH_BYTES"
	envMaxConcurrentUploads   = "MAX_CONCURRENT_UPLOADS"
	envRabbitMQURL            = "RABBITMQ_URL"
	envRabbitMQResultPrefetch = "RABBITMQ_RESULT_PREFETCH"
	envCORSAllowedOrigins     = "CORS_ALLOWED_ORIGINS"

	defaultHTTPAddr               = ":8080"
	defaultLogLevel               = "info"
	defaultShutdownTimeout        = 10 * time.Second
	defaultDataDir                = "./data"
	defaultMaxUploadBytes         = int64(20 << 20)
	defaultMaxFilesPerBatch       = 200
	defaultMaxBatchBytes          = int64(2 << 30)
	defaultMaxConcurrentUploads   = 2
	maxUploadBytesCeiling         = int64(1 << 30)
	maxFilesPerBatchCeiling       = 10000
	maxBatchBytesCeiling          = int64(8 << 30)
	maxConcurrentUploadsCeiling   = 16
	maxResultPrefetchCeiling      = 100
	defaultRabbitMQURL            = "amqp://guest:guest@localhost:5672/"
	defaultRabbitMQResultPrefetch = 10
	defaultCORSAllowedOrigin      = "http://localhost:3000"
)

// Config contains runtime settings loaded from the environment.
type Config struct {
	HTTPAddr               string
	LogLevel               slog.Level
	ShutdownTimeout        time.Duration
	DataDir                string
	DBPath                 string
	MaxUploadBytes         int64
	MaxFilesPerBatch       int
	MaxBatchBytes          int64
	MaxConcurrentUploads   int
	RabbitMQURL            string
	RabbitMQResultPrefetch int
	CORSAllowedOrigins     []string
	// Warnings are non-fatal configuration concerns that the caller should log.
	Warnings []string
}

// Load reads and validates configuration from environment variables.
func Load() (Config, error) {
	dataDir := envOrDefault(envDataDir, defaultDataDir)

	cfg := Config{
		HTTPAddr:               envOrDefault(envHTTPAddr, defaultHTTPAddr),
		ShutdownTimeout:        defaultShutdownTimeout,
		DataDir:                filepath.Clean(dataDir),
		DBPath:                 filepath.Clean(envOrDefault(envDBPath, filepath.Join(dataDir, "db.sqlite"))),
		MaxUploadBytes:         defaultMaxUploadBytes,
		MaxFilesPerBatch:       defaultMaxFilesPerBatch,
		MaxBatchBytes:          defaultMaxBatchBytes,
		MaxConcurrentUploads:   defaultMaxConcurrentUploads,
		RabbitMQURL:            envOrDefault(envRabbitMQURL, defaultRabbitMQURL),
		RabbitMQResultPrefetch: defaultRabbitMQResultPrefetch,
		CORSAllowedOrigins:     parseOrigins(envOrDefault(envCORSAllowedOrigins, defaultCORSAllowedOrigin)),
	}

	level, err := parseLogLevel(envOrDefault(envLogLevel, defaultLogLevel))
	if err != nil {
		return Config{}, err
	}
	cfg.LogLevel = level

	if raw := strings.TrimSpace(os.Getenv(envShutdownTimeout)); raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse %s %q: %w", envShutdownTimeout, raw, err)
		}
		if timeout <= 0 {
			return Config{}, fmt.Errorf("%s must be positive, got %s", envShutdownTimeout, timeout)
		}
		cfg.ShutdownTimeout = timeout
	}

	maxUploadBytes, err := positiveInt64FromEnv(envMaxUploadBytes, defaultMaxUploadBytes)
	if err != nil {
		return Config{}, err
	}
	if maxUploadBytes > maxUploadBytesCeiling {
		return Config{}, fmt.Errorf(
			"%s must not exceed %d bytes, got %d",
			envMaxUploadBytes, maxUploadBytesCeiling, maxUploadBytes,
		)
	}
	cfg.MaxUploadBytes = maxUploadBytes

	maxFilesPerBatch, err := positiveIntFromEnv(envMaxFilesPerBatch, defaultMaxFilesPerBatch)
	if err != nil {
		return Config{}, err
	}
	if maxFilesPerBatch > maxFilesPerBatchCeiling {
		return Config{}, fmt.Errorf(
			"%s must not exceed %d, got %d",
			envMaxFilesPerBatch, maxFilesPerBatchCeiling, maxFilesPerBatch,
		)
	}
	cfg.MaxFilesPerBatch = maxFilesPerBatch

	maxBatchBytes, err := positiveInt64FromEnv(envMaxBatchBytes, defaultMaxBatchBytes)
	if err != nil {
		return Config{}, err
	}
	if maxBatchBytes < cfg.MaxUploadBytes {
		return Config{}, fmt.Errorf(
			"%s must be at least %s (%d bytes), got %d",
			envMaxBatchBytes, envMaxUploadBytes, cfg.MaxUploadBytes, maxBatchBytes,
		)
	}
	if maxBatchBytes > maxBatchBytesCeiling {
		return Config{}, fmt.Errorf(
			"%s must not exceed %d bytes, got %d",
			envMaxBatchBytes, maxBatchBytesCeiling, maxBatchBytes,
		)
	}
	cfg.MaxBatchBytes = maxBatchBytes

	concurrency, err := positiveIntFromEnv(envMaxConcurrentUploads, defaultMaxConcurrentUploads)
	if err != nil {
		return Config{}, err
	}
	if concurrency > maxConcurrentUploadsCeiling {
		return Config{}, fmt.Errorf(
			"%s must not exceed %d, got %d",
			envMaxConcurrentUploads, maxConcurrentUploadsCeiling, concurrency,
		)
	}
	cfg.MaxConcurrentUploads = concurrency

	prefetch, err := positiveIntFromEnv(envRabbitMQResultPrefetch, defaultRabbitMQResultPrefetch)
	if err != nil {
		return Config{}, err
	}
	if prefetch > maxResultPrefetchCeiling {
		return Config{}, fmt.Errorf(
			"%s must not exceed %d, got %d",
			envRabbitMQResultPrefetch, maxResultPrefetchCeiling, prefetch,
		)
	}
	cfg.RabbitMQResultPrefetch = prefetch

	if err := validateAMQPURL(cfg.RabbitMQURL); err != nil {
		return Config{}, err
	}

	if strings.TrimSpace(cfg.HTTPAddr) == "" {
		return Config{}, fmt.Errorf("%s must not be empty", envHTTPAddr)
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return Config{}, fmt.Errorf("%s must not be empty", envDataDir)
	}
	if strings.TrimSpace(cfg.DBPath) == "" {
		return Config{}, fmt.Errorf("%s must not be empty", envDBPath)
	}
	for _, origin := range cfg.CORSAllowedOrigins {
		if origin == "*" {
			return Config{}, fmt.Errorf(
				"%s must not contain \"*\": list explicit origins so credentials and uploads stay scoped",
				envCORSAllowedOrigins,
			)
		}
	}
	if !filepath.IsAbs(cfg.DataDir) {
		cfg.Warnings = append(cfg.Warnings, fmt.Sprintf(
			"%s is relative (%q); it resolves against the process working directory",
			envDataDir, cfg.DataDir,
		))
	}
	if !filepath.IsAbs(cfg.DBPath) {
		cfg.Warnings = append(cfg.Warnings, fmt.Sprintf(
			"%s is relative (%q); it resolves against the process working directory",
			envDBPath, cfg.DBPath,
		))
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func positiveInt64FromEnv(key string, fallback int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s %q: %w", key, raw, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %d", key, value)
	}
	return value, nil
}

func positiveIntFromEnv(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s %q: %w", key, raw, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be positive, got %d", key, value)
	}
	return value, nil
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		origins = append(origins, origin)
	}
	if len(origins) == 0 {
		return []string{defaultCORSAllowedOrigin}
	}
	return origins
}

func validateAMQPURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		// url.Parse errors embed the original string, including the password.
		// Do not wrap it into configuration errors that are logged at startup.
		return fmt.Errorf("%s is not a valid URL", envRabbitMQURL)
	}
	switch parsed.Scheme {
	case "amqp", "amqps":
	default:
		return fmt.Errorf("%s must use amqp or amqps scheme, got %q", envRabbitMQURL, parsed.Scheme)
	}
	if parsed.Host == "" {
		return fmt.Errorf("%s must include a host", envRabbitMQURL)
	}
	return nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unsupported %s %q", envLogLevel, raw)
	}
}
