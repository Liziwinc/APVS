package storage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

const testTaskID = "0123456789abcdef"

func newTestStore(t *testing.T, maxUploadBytes int64) *Store {
	t.Helper()

	store, err := New(t.TempDir(), maxUploadBytes)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return store
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 255, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestStore_SaveInput_JPEG(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	content := encodeJPEG(t)

	path, format, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("SaveInput() error = %v", err)
	}

	if format != FormatJPEG {
		t.Fatalf("format = %q, want %q", format, FormatJPEG)
	}
	if want := filepath.Join(store.root, "input", testTaskID+".jpg"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(saved, content) {
		t.Fatal("saved file content differs from input")
	}
}

func TestStore_SaveInput_PNG(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	content := encodePNG(t)

	path, format, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader(content))
	if err != nil {
		t.Fatalf("SaveInput() error = %v", err)
	}

	if format != FormatPNG {
		t.Fatalf("format = %q, want %q", format, FormatPNG)
	}
	if want := filepath.Join(store.root, "input", testTaskID+".png"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(saved, content) {
		t.Fatal("saved file content differs from input")
	}
}

func TestStore_SaveInput_RejectsUnsupportedFormat(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)

	_, _, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader([]byte("not an image")))
	if !errors.Is(err, ErrUnsupportedImage) {
		t.Fatalf("SaveInput() error = %v, want ErrUnsupportedImage", err)
	}
}

func TestStore_SaveInput_RejectsOversize(t *testing.T) {
	t.Parallel()

	content := encodeJPEG(t)
	store := newTestStore(t, int64(len(content)-1))

	_, _, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader(content))
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("SaveInput() error = %v, want ErrFileTooLarge", err)
	}
}

func TestStore_SaveInput_RejectsUnsafeTaskID(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	content := encodeJPEG(t)

	tests := []struct {
		name   string
		taskID string
	}{
		{name: "empty", taskID: ""},
		{name: "too short", taskID: "abc"},
		{name: "path traversal", taskID: "../0123456789abcdef"},
		{name: "slash", taskID: "0123456789abcde/"},
		{name: "uppercase", taskID: "0123456789ABCDEF"},
		{name: "non hex", taskID: "0123456789abcdeg"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, _, err := store.SaveInput(context.Background(), tt.taskID, bytes.NewReader(content))
			if !errors.Is(err, ErrInvalidTaskID) {
				t.Fatalf("SaveInput() error = %v, want ErrInvalidTaskID", err)
			}
		})
	}
}

func TestStore_SaveInput_ContextCanceled(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := store.SaveInput(ctx, testTaskID, bytes.NewReader(encodeJPEG(t)))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveInput() error = %v, want context.Canceled", err)
	}
}

func TestStore_ResolveInput(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	path, _, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader(encodeJPEG(t)))
	if err != nil {
		t.Fatalf("SaveInput() error = %v", err)
	}

	got, err := store.ResolveInput(testTaskID)
	if err != nil {
		t.Fatalf("ResolveInput() error = %v", err)
	}
	if got != path {
		t.Fatalf("ResolveInput() = %q, want %q", got, path)
	}
}

func TestStore_ResolveInput_NotFound(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)

	_, err := store.ResolveInput(testTaskID)
	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("ResolveInput() error = %v, want ErrFileNotFound", err)
	}
}

func TestStore_ResolveOutput_NotFound(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)

	_, err := store.ResolveOutput(testTaskID)
	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("ResolveOutput() error = %v, want ErrFileNotFound", err)
	}
}

func TestStore_OutputPath(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)

	got, err := store.OutputPath(testTaskID)
	if err != nil {
		t.Fatalf("OutputPath() error = %v", err)
	}
	want := filepath.Join(store.root, "output", testTaskID+".jpg")
	if got != want {
		t.Fatalf("OutputPath() = %q, want %q", got, want)
	}
}

func TestStore_RemoveInput(t *testing.T) {
	t.Parallel()

	store := newTestStore(t, 1<<20)
	path, _, err := store.SaveInput(context.Background(), testTaskID, bytes.NewReader(encodeJPEG(t)))
	if err != nil {
		t.Fatalf("SaveInput() error = %v", err)
	}

	if err := store.RemoveInput(testTaskID); err != nil {
		t.Fatalf("RemoveInput() error = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat removed file error = %v, want os.ErrNotExist", err)
	}
	if err := store.RemoveInput(testTaskID); err != nil {
		t.Fatalf("RemoveInput() second call error = %v", err)
	}
}

func TestStore_New_RejectsInvalidArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		root           string
		maxUploadBytes int64
	}{
		{name: "empty root", root: "", maxUploadBytes: 1},
		{name: "zero limit", root: t.TempDir(), maxUploadBytes: 0},
		{name: "negative limit", root: t.TempDir(), maxUploadBytes: -1},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := New(tt.root, tt.maxUploadBytes); err == nil {
				t.Fatal("New() error = nil, want error")
			}
		})
	}
}
