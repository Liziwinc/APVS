package config

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		envHTTPAddr,
		envLogLevel,
		envShutdownTimeout,
		envDataDir,
		envDBPath,
		envMaxUploadBytes,
		envMaxFilesPerBatch,
		envMaxBatchBytes,
		envMaxConcurrentUploads,
		envRabbitMQURL,
		envRabbitMQResultPrefetch,
		envCORSAllowedOrigins,
	} {
		t.Setenv(key, "")
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr != defaultHTTPAddr {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, defaultHTTPAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
	if cfg.ShutdownTimeout != defaultShutdownTimeout {
		t.Fatalf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, defaultShutdownTimeout)
	}
	if cfg.DataDir != filepath.Clean(defaultDataDir) {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, filepath.Clean(defaultDataDir))
	}
	if cfg.DBPath != filepath.Join(defaultDataDir, "db.sqlite") {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, filepath.Join(defaultDataDir, "db.sqlite"))
	}
	if cfg.MaxUploadBytes != defaultMaxUploadBytes {
		t.Fatalf("MaxUploadBytes = %d, want %d", cfg.MaxUploadBytes, defaultMaxUploadBytes)
	}
	if cfg.MaxFilesPerBatch != defaultMaxFilesPerBatch {
		t.Fatalf("MaxFilesPerBatch = %d, want %d", cfg.MaxFilesPerBatch, defaultMaxFilesPerBatch)
	}
	if cfg.MaxBatchBytes != defaultMaxBatchBytes {
		t.Fatalf("MaxBatchBytes = %d, want %d", cfg.MaxBatchBytes, defaultMaxBatchBytes)
	}
	if cfg.MaxConcurrentUploads != defaultMaxConcurrentUploads {
		t.Fatalf("MaxConcurrentUploads = %d, want %d", cfg.MaxConcurrentUploads, defaultMaxConcurrentUploads)
	}
	if cfg.RabbitMQURL != defaultRabbitMQURL {
		t.Fatalf("RabbitMQURL = %q, want %q", cfg.RabbitMQURL, defaultRabbitMQURL)
	}
	if cfg.RabbitMQResultPrefetch != defaultRabbitMQResultPrefetch {
		t.Fatalf("RabbitMQResultPrefetch = %d, want %d", cfg.RabbitMQResultPrefetch, defaultRabbitMQResultPrefetch)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != defaultCORSAllowedOrigin {
		t.Fatalf("CORSAllowedOrigins = %v, want [%s]", cfg.CORSAllowedOrigins, defaultCORSAllowedOrigin)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	clearEnv(t)
	t.Setenv(envHTTPAddr, "127.0.0.1:9090")
	t.Setenv(envLogLevel, "debug")
	t.Setenv(envShutdownTimeout, "3s")
	t.Setenv(envDataDir, "custom-data")
	t.Setenv(envDBPath, "custom-db/app.sqlite")
	t.Setenv(envMaxUploadBytes, "1024")
	t.Setenv(envMaxFilesPerBatch, "7")
	t.Setenv(envMaxBatchBytes, "1048576")
	t.Setenv(envMaxConcurrentUploads, "4")
	t.Setenv(envRabbitMQURL, "amqp://user:pass@rabbitmq:5672/vhost")
	t.Setenv(envRabbitMQResultPrefetch, "20")
	t.Setenv(envCORSAllowedOrigins, "https://app.example.com, http://localhost:3000")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr != "127.0.0.1:9090" {
		t.Fatalf("HTTPAddr = %q, want %q", cfg.HTTPAddr, "127.0.0.1:9090")
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelDebug)
	}
	if cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, 3*time.Second)
	}
	if cfg.DataDir != "custom-data" {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, "custom-data")
	}
	if cfg.DBPath != "custom-db/app.sqlite" {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, "custom-db/app.sqlite")
	}
	if cfg.MaxUploadBytes != 1024 {
		t.Fatalf("MaxUploadBytes = %d, want %d", cfg.MaxUploadBytes, 1024)
	}
	if cfg.MaxFilesPerBatch != 7 {
		t.Fatalf("MaxFilesPerBatch = %d, want %d", cfg.MaxFilesPerBatch, 7)
	}
	if cfg.MaxBatchBytes != 1048576 {
		t.Fatalf("MaxBatchBytes = %d, want %d", cfg.MaxBatchBytes, 1048576)
	}
	if cfg.MaxConcurrentUploads != 4 {
		t.Fatalf("MaxConcurrentUploads = %d, want %d", cfg.MaxConcurrentUploads, 4)
	}
	if cfg.RabbitMQURL != "amqp://user:pass@rabbitmq:5672/vhost" {
		t.Fatalf("RabbitMQURL = %q, want %q", cfg.RabbitMQURL, "amqp://user:pass@rabbitmq:5672/vhost")
	}
	if cfg.RabbitMQResultPrefetch != 20 {
		t.Fatalf("RabbitMQResultPrefetch = %d, want %d", cfg.RabbitMQResultPrefetch, 20)
	}
	wantOrigins := []string{"https://app.example.com", "http://localhost:3000"}
	if len(cfg.CORSAllowedOrigins) != len(wantOrigins) {
		t.Fatalf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
	for i := range wantOrigins {
		if cfg.CORSAllowedOrigins[i] != wantOrigins[i] {
			t.Fatalf("CORSAllowedOrigins[%d] = %q, want %q", i, cfg.CORSAllowedOrigins[i], wantOrigins[i])
		}
	}
}

func TestLoad_DerivesDBPathFromDataDir(t *testing.T) {
	clearEnv(t)
	t.Setenv(envDataDir, "/srv/apvs/data")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := filepath.Join("/srv/apvs/data", "db.sqlite")
	if cfg.DBPath != want {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, want)
	}
}

func TestLoad_InvalidValues(t *testing.T) {
	tests := []struct {
		name                 string
		logLevel             string
		shutdownTimeout      string
		maxUploadBytes       string
		maxFilesPerBatch     string
		maxBatchBytes        string
		maxConcurrentUploads string
		rabbitMQURL          string
		resultPrefetch       string
		corsOrigins          string
	}{
		{name: "unsupported log level", logLevel: "verbose"},
		{name: "invalid shutdown duration", logLevel: "info", shutdownTimeout: "soon"},
		{name: "non-positive shutdown duration", logLevel: "info", shutdownTimeout: "0s"},
		{name: "invalid max upload bytes", logLevel: "info", maxUploadBytes: "abc"},
		{name: "non-positive max upload bytes", logLevel: "info", maxUploadBytes: "0"},
		{name: "max upload above ceiling", logLevel: "info", maxUploadBytes: "1073741825"},
		{name: "invalid max files", logLevel: "info", maxFilesPerBatch: "1.5"},
		{name: "non-positive max files", logLevel: "info", maxFilesPerBatch: "-1"},
		{name: "max files above ceiling", logLevel: "info", maxFilesPerBatch: "10001"},
		{name: "invalid max batch bytes", logLevel: "info", maxBatchBytes: "abc"},
		{name: "non-positive max batch bytes", logLevel: "info", maxBatchBytes: "0"},
		{name: "max batch smaller than a file", logLevel: "info", maxUploadBytes: "1048576", maxBatchBytes: "1024"},
		{name: "max batch above ceiling", logLevel: "info", maxBatchBytes: "17179869184"},
		{name: "invalid concurrency", logLevel: "info", maxConcurrentUploads: "many"},
		{name: "non-positive concurrency", logLevel: "info", maxConcurrentUploads: "0"},
		{name: "concurrency above ceiling", logLevel: "info", maxConcurrentUploads: "100"},
		{name: "invalid result prefetch", logLevel: "info", resultPrefetch: "many"},
		{name: "non-positive result prefetch", logLevel: "info", resultPrefetch: "0"},
		{name: "result prefetch above ceiling", logLevel: "info", resultPrefetch: "101"},
		{name: "unsupported amqp scheme", logLevel: "info", rabbitMQURL: "http://rabbitmq:5672/"},
		{name: "missing amqp host", logLevel: "info", rabbitMQURL: "amqp:///vhost"},
		{name: "cors wildcard", logLevel: "info", corsOrigins: "*"},
		{name: "cors wildcard among origins", logLevel: "info", corsOrigins: "http://localhost:3000,*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(envHTTPAddr, ":8080")
			t.Setenv(envLogLevel, tt.logLevel)
			t.Setenv(envShutdownTimeout, tt.shutdownTimeout)
			t.Setenv(envMaxUploadBytes, tt.maxUploadBytes)
			t.Setenv(envMaxFilesPerBatch, tt.maxFilesPerBatch)
			t.Setenv(envMaxBatchBytes, tt.maxBatchBytes)
			t.Setenv(envMaxConcurrentUploads, tt.maxConcurrentUploads)
			t.Setenv(envRabbitMQURL, tt.rabbitMQURL)
			t.Setenv(envRabbitMQResultPrefetch, tt.resultPrefetch)
			t.Setenv(envCORSAllowedOrigins, tt.corsOrigins)

			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}

func TestLoad_WhitespaceFallsBackToDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv(envMaxUploadBytes, "  ")
	t.Setenv(envMaxFilesPerBatch, "  ")
	t.Setenv(envRabbitMQResultPrefetch, "  ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MaxUploadBytes != defaultMaxUploadBytes ||
		cfg.MaxFilesPerBatch != defaultMaxFilesPerBatch ||
		cfg.RabbitMQResultPrefetch != defaultRabbitMQResultPrefetch {
		t.Fatalf("whitespace values did not fall back: %+v", cfg)
	}
}

func TestLoad_WarnsOnRelativePaths(t *testing.T) {
	clearEnv(t)
	t.Setenv(envDataDir, "relative-data")
	t.Setenv(envDBPath, "relative.sqlite")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Warnings) < 2 {
		t.Fatalf("Warnings = %v, want one per relative path", cfg.Warnings)
	}
}

func TestLoad_NoWarningsForAbsolutePaths(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	t.Setenv(envDataDir, dir)
	t.Setenv(envDBPath, filepath.Join(dir, "db.sqlite"))

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("Warnings = %v, want none", cfg.Warnings)
	}
}

func TestLoad_AMQPURLParseErrorDoesNotLeakPassword(t *testing.T) {
	clearEnv(t)
	t.Setenv(envRabbitMQURL, "amqp://user:supersecret@rabbitmq:notaport/")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("Load() error leaks the password: %v", err)
	}
}

func TestParseOrigins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{name: "single", raw: "http://localhost:3000", want: []string{"http://localhost:3000"}},
		{name: "multiple with spaces", raw: "a, b ,c", want: []string{"a", "b", "c"}},
		{name: "empty entries skipped", raw: ",a,,b,", want: []string{"a", "b"}},
		{name: "only commas", raw: ",,,", want: []string{defaultCORSAllowedOrigin}},
		{name: "wildcard", raw: "*", want: []string{"*"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := parseOrigins(tt.raw)
			if len(got) != len(tt.want) {
				t.Fatalf("parseOrigins(%q) = %v, want %v", tt.raw, got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("parseOrigins(%q)[%d] = %q, want %q", tt.raw, i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    slog.Level
		wantErr bool
	}{
		{name: "debug", input: "debug", want: slog.LevelDebug},
		{name: "info", input: "info", want: slog.LevelInfo},
		{name: "warn", input: "warn", want: slog.LevelWarn},
		{name: "warning", input: "warning", want: slog.LevelWarn},
		{name: "error", input: "error", want: slog.LevelError},
		{name: "case insensitive", input: "INFO", want: slog.LevelInfo},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown", input: "verbose", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseLogLevel(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseLogLevel(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("parseLogLevel(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
