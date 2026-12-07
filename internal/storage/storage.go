package storage

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrUnsupportedImage indicates that the upload is not a supported image.
	ErrUnsupportedImage = errors.New("unsupported image format")
	// ErrFileTooLarge indicates that the upload exceeds the configured limit.
	ErrFileTooLarge = errors.New("file too large")
	// ErrInvalidTaskID indicates that a task ID is unsafe or malformed.
	ErrInvalidTaskID = errors.New("invalid task id")
	// ErrFileNotFound indicates that an image file does not exist.
	ErrFileNotFound = errors.New("file not found")
)

// Format is a supported image format and its file extension.
type Format string

const (
	FormatJPEG Format = "jpg"
	FormatPNG  Format = "png"
)

// maxImagePixels bounds decoded image dimensions to reject decompression
// bombs before the full decoder allocates memory for them.
const maxImagePixels = int64(50_000_000)

// Extension returns the file extension for the format.
func (f Format) Extension() string {
	return string(f)
}

// Store manages input and output image files under a shared data directory.
type Store struct {
	root           string
	inputDir       string
	outputDir      string
	maxUploadBytes int64
}

// New creates the input/output directories and returns a Store.
func New(root string, maxUploadBytes int64) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("storage root is empty")
	}
	if maxUploadBytes <= 0 {
		return nil, fmt.Errorf("max upload bytes must be positive, got %d", maxUploadBytes)
	}

	inputDir := filepath.Join(root, "input")
	outputDir := filepath.Join(root, "output")
	for _, dir := range []string{inputDir, outputDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create storage directory %s: %w", dir, err)
		}
	}

	return &Store{
		root:           root,
		inputDir:       inputDir,
		outputDir:      outputDir,
		maxUploadBytes: maxUploadBytes,
	}, nil
}

// Root returns the data directory root.
func (s *Store) Root() string {
	return s.root
}

// SaveInput validates an image and atomically stores it as input/{taskID}.{ext}.
func (s *Store) SaveInput(ctx context.Context, taskID string, reader io.Reader) (string, Format, error) {
	if err := validateTaskID(taskID); err != nil {
		return "", "", err
	}
	if reader == nil {
		return "", "", errors.New("input reader is nil")
	}

	format, imageReader, err := detectFormat(reader)
	if err != nil {
		return "", "", err
	}

	tmp, err := os.CreateTemp(s.inputDir, ".upload-*")
	if err != nil {
		return "", "", fmt.Errorf("create temp input file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	limited := io.LimitReader(&contextReader{ctx: ctx, reader: imageReader}, s.maxUploadBytes+1)
	written, err := io.Copy(tmp, limited)
	if err != nil {
		_ = tmp.Close()
		return "", "", fmt.Errorf("write input file: %w", err)
	}
	if written > s.maxUploadBytes {
		_ = tmp.Close()
		return "", "", fmt.Errorf("%w: limit %d bytes", ErrFileTooLarge, s.maxUploadBytes)
	}

	// CreateTemp uses 0600. Workers run in another container, so the input
	// file must stay readable after rename.
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return "", "", fmt.Errorf("set input file permissions: %w", err)
	}

	// DecodeConfig only reads the header. A truncated file with a valid header
	// would otherwise reach a worker and fail there, after the task is queued.
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		_ = tmp.Close()
		return "", "", fmt.Errorf("rewind input file: %w", err)
	}
	if _, _, err := image.Decode(tmp); err != nil {
		_ = tmp.Close()
		return "", "", fmt.Errorf("%w: decode: %v", ErrUnsupportedImage, err)
	}

	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", "", fmt.Errorf("sync input file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", "", fmt.Errorf("close input file: %w", err)
	}

	finalPath := filepath.Join(s.inputDir, taskID+"."+format.Extension())
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", "", fmt.Errorf("rename input file: %w", err)
	}
	// The file content is already synced, but the directory entry is not.
	// Without this a power loss can leave the task in SQLite while the file
	// disappears from /data/input.
	if err := syncDir(s.inputDir); err != nil {
		return "", "", fmt.Errorf("sync input directory: %w", err)
	}
	return finalPath, format, nil
}

// ResolveInput returns the stored input path for a task.
func (s *Store) ResolveInput(taskID string) (string, error) {
	return s.findFile(taskID, s.inputDir, FormatJPEG, FormatPNG)
}

// ResolveOutput returns the stored output path for a task.
func (s *Store) ResolveOutput(taskID string) (string, error) {
	return s.findFile(taskID, s.outputDir, FormatJPEG)
}

// OutputPath returns the expected output path for a task.
func (s *Store) OutputPath(taskID string) (string, error) {
	if err := validateTaskID(taskID); err != nil {
		return "", err
	}
	return filepath.Join(s.outputDir, taskID+"."+FormatJPEG.Extension()), nil
}

// RemoveInput removes a stored input file if it exists.
func (s *Store) RemoveInput(taskID string) error {
	if err := validateTaskID(taskID); err != nil {
		return err
	}
	// os.Remove already ignores a missing file, so there is no need to stat
	// first and race with another cleanup.
	for _, format := range []Format{FormatJPEG, FormatPNG} {
		path := filepath.Join(s.inputDir, taskID+"."+format.Extension())
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove input %s: %w", path, err)
		}
	}
	return nil
}

func (s *Store) findFile(taskID, dir string, formats ...Format) (string, error) {
	if err := validateTaskID(taskID); err != nil {
		return "", err
	}

	found := make([]string, 0, len(formats))
	for _, format := range formats {
		path := filepath.Join(dir, taskID+"."+format.Extension())
		info, err := os.Stat(path)
		switch {
		case err == nil && !info.IsDir():
			found = append(found, path)
		case err == nil:
			continue
		case errors.Is(err, os.ErrNotExist):
			continue
		default:
			return "", fmt.Errorf("stat %s: %w", path, err)
		}
	}

	if len(found) == 0 {
		return "", fmt.Errorf("file for task %s: %w", taskID, ErrFileNotFound)
	}
	if len(found) > 1 {
		// Both .jpg and .png exist for one task: a bug or a leftover from an
		// older run. Keep the deterministic first match but make it visible.
		slog.Warn("multiple files for task, using the first",
			"task_id", taskID,
			"chosen", found[0],
			"duplicates", found[1:],
		)
	}
	return found[0], nil
}

func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() {
		_ = handle.Close()
	}()
	return handle.Sync()
}

func detectFormat(reader io.Reader) (Format, io.Reader, error) {
	buffered := bufio.NewReader(reader)
	var consumed bytes.Buffer
	tee := io.TeeReader(buffered, &consumed)

	imageConfig, format, err := image.DecodeConfig(tee)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %v", ErrUnsupportedImage, err)
	}
	if imageConfig.Width <= 0 || imageConfig.Height <= 0 {
		return "", nil, fmt.Errorf("%w: invalid dimensions %dx%d", ErrUnsupportedImage, imageConfig.Width, imageConfig.Height)
	}
	if pixels := int64(imageConfig.Width) * int64(imageConfig.Height); pixels > maxImagePixels {
		return "", nil, fmt.Errorf(
			"%w: %dx%d exceeds %d pixels",
			ErrUnsupportedImage, imageConfig.Width, imageConfig.Height, maxImagePixels,
		)
	}

	switch format {
	case "jpeg":
		return FormatJPEG, io.MultiReader(&consumed, buffered), nil
	case "png":
		return FormatPNG, io.MultiReader(&consumed, buffered), nil
	default:
		return "", nil, fmt.Errorf("%w: %s", ErrUnsupportedImage, format)
	}
}

func validateTaskID(taskID string) error {
	if len(taskID) < 8 || len(taskID) > 64 {
		return fmt.Errorf("%w: length must be between 8 and 64 characters", ErrInvalidTaskID)
	}
	for _, char := range taskID {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return fmt.Errorf("%w: %q", ErrInvalidTaskID, taskID)
		}
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
	}
	return r.reader.Read(p)
}
